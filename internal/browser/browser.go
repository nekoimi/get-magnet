package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
	"github.com/nekoimi/get-magnet/internal/config"
)

type Client struct {
	Config config.Config
	pacer  pagePacer
}

var ErrManual = errors.New("请在远程浏览器中完成登录或站点验证，然后重新发起")
var ErrAgeTimeout = errors.New("等待年龄确认超时，请在远程浏览器中打开入口页并完成确认后重试")
var ErrAgeRequired = errors.New("年龄确认未完成，请检查专用 Profile 的确认设置和站点提示")
var ErrDisconnected = errors.New("浏览器连接已断开，已保存的资料会在下次采集时跳过")
var ErrRateLimited = errors.New("站点提示 Please take a rest.，已停止本次任务并暂停访问 15 分钟，请休息后重新发起")

// Rules are supplied by a compiled source, never by task input.
type Rules struct {
	Selector, State, Confirm string
	Image                    *ElementImage
}

// Optional snapshot of an element on the rendered page. No arbitrary URL fetch.
type ElementImage struct {
	MetadataOnly bool
	MaxBytes     int
	Selector     string
	PNG          []byte
}
type Page func(string, Rules) (string, string, error)

func (c *Client) endpoint(ctx context.Context) (string, error) {
	cfg := c.Config
	if cfg.Manager == "" || cfg.Profile == "" {
		return "", errors.New("未配置远程浏览器，请设置 CLOAK_MANAGER_URL 和 CLOAK_PROFILE_ID")
	}
	base := cfg.Manager + "/api/profiles/" + url.PathEscape(cfg.Profile)
	for _, op := range []struct{ method, path string }{{"POST", "/launch"}, {"GET", "/cdp/json/version"}} {
		req, err := http.NewRequestWithContext(ctx, op.method, base+op.path, nil)
		if err != nil {
			return "", errors.New("浏览器管理器地址无效")
		}
		if cfg.Token != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.Token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return "", errors.New("无法连接浏览器管理器")
		}
		defer res.Body.Close()
		if op.method == "POST" && (res.StatusCode == 409 || res.StatusCode/100 == 2) {
			continue
		}
		if res.StatusCode != 200 {
			return "", fmt.Errorf("浏览器管理器返回 HTTP %d", res.StatusCode)
		}
		var data struct {
			WS string `json:"webSocketDebuggerUrl"`
		}
		if json.NewDecoder(res.Body).Decode(&data) != nil || data.WS == "" {
			return "", errors.New("浏览器未返回 CDP 地址")
		}
		return data.WS, nil
	}
	return "", errors.New("浏览器启动失败")
}

// A remote allocator creates a fresh tab. Cancel the tab before disconnecting;
// the shared browser and its other tabs belong to the operator.
func (c *Client) Open(ctx context.Context, onAge func(bool) error) (Page, func(), error) {
	setup, done := context.WithTimeout(ctx, 40*time.Second)
	defer done()
	ws, err := c.endpoint(setup)
	if err != nil {
		return nil, nil, err
	}
	allocator, disconnect := remote.NewAllocator(ctx, ws, remote.WithDialTimeout(20*time.Second))
	tab, closeTab := chromedp.NewContext(allocator)
	closeAll := func() { closeTab(); disconnect() }
	// Initialize the tab before applying per-page timeouts.
	timeout := time.AfterFunc(20*time.Second, closeTab)
	err = chromedp.Do(tab)
	timeout.Stop()
	if err != nil {
		closeAll()
		return nil, nil, errors.New("无法连接 Chromium，请检查浏览器状态")
	}
	return func(raw string, rules Rules) (string, string, error) {
		interval := c.Config.PageIntervalSeconds
		if interval <= 0 {
			interval = 10
		}
		// Share pacing across tabs and batches, including failed-page retries.
		// Waiting must not consume the page's navigation timeout.
		if err := c.pacer.wait(tab, raw, time.Duration(interval)*time.Second); err != nil {
			return "", "", err
		}
		page, cancel := context.WithTimeout(tab, 35*time.Second)
		defer cancel()
		pageError := func() error {
			if tab.Err() != nil {
				return ErrDisconnected
			}
			return errors.New("页面加载失败或超时，请检查浏览器及页面结构")
		}
		// Image backfill needs only the identity block. Slow unrelated posters
		// on an actor page must not hold up the entire queue. The source still
		// validates the final URL and identity before accepting any picture.
		nav := page
		metadata := rules.Image != nil && rules.Image.MetadataOnly
		if metadata {
			var cancelNav context.CancelFunc
			nav, cancelNav = context.WithTimeout(page, 6*time.Second)
			defer cancelNav()
		}
		if err := chromedp.Do(nav, chromedp.Navigate(raw)); err != nil {
			if !metadata || nav.Err() != context.DeadlineExceeded {
				return "", "", pageError()
			}
			current, e := chromedp.Run(page, chromedp.Evaluate[string]("location.href"))
			if e != nil || current != raw {
				return "", "", pageError()
			}
		}
		state, err := chromedp.Run(page, chromedp.PollFunction[string](rules.State,
			chromedp.WithPollingArgs(rules.Selector), chromedp.WithPollingTimeout(0)))
		if err != nil {
			return "", "", pageError()
		}
		if state == "age" {
			state, err = c.handleAge(tab, rules, onAge)
			if err != nil {
				return "", "", err
			}
		}
		if state == "manual" {
			return "", "", ErrManual
		}
		if state == "limited" {
			c.pacer.limit(raw)
			return "", "", ErrRateLimited
		}
		// Capture the URL and HTML together after any age-confirmation redirect.
		read, finish := context.WithTimeout(tab, 10*time.Second)
		defer finish()
		snapshot, err := chromedp.Run(read, chromedp.Evaluate[[2]string](
			"[location.href, document.documentElement.outerHTML]"))
		if err != nil {
			return "", "", pageError()
		}
		if im := rules.Image; im != nil {
			imgCtx, stop := context.WithTimeout(read, 2*time.Second)
			defer stop()
			png, e := chromedp.Run(imgCtx, chromedp.Screenshot(im.Selector))
			if e == nil && len(png) <= max(im.MaxBytes, 256<<10) {
				im.PNG = png
			}
		}
		return snapshot[1], snapshot[0], nil
	}, closeAll, nil
}

func (c *Client) handleAge(tab context.Context, rules Rules, onAge func(bool) error) (string, error) {
	if c.Config.AutoConfirmAge && rules.Confirm != "" {
		// Click at most once. A navigation can destroy the evaluation context.
		clickCtx, cancel := context.WithTimeout(tab, 5*time.Second)
		clicked, err := chromedp.Run(clickCtx, chromedp.Evaluate[bool](rules.Confirm))
		cancel()
		if err == nil && !clicked {
			return "", ErrAgeRequired
		}
		return waitForAge(tab, rules, 30*time.Second)
	}
	if err := onAge(true); err != nil {
		return "", err
	}
	state, err := waitForAge(tab, rules, 3*time.Minute)
	if err != nil {
		return "", err
	}
	return state, onAge(false)
}

// Re-evaluate after navigation as the site may reload after confirmation.
func waitForAge(tab context.Context, rules Rules, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(tab, timeout)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	expr := fmt.Sprintf("(%s)(%q) || 'loading'", rules.State, rules.Selector)
	for {
		select {
		case <-ctx.Done():
			if tab.Err() != nil {
				return "", ErrDisconnected
			}
			return "", ErrAgeTimeout
		case <-ticker.C:
			state, err := chromedp.Run(ctx, chromedp.Evaluate[string](expr))
			if err == nil && (state == "ready" || state == "manual" || state == "limited") {
				return state, nil
			}
		}
	}
}
