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

type Client struct{ Config config.Config }

var ErrManual = errors.New("请在远程浏览器中完成登录或站点验证，然后重新发起")
var ErrAgeTimeout = errors.New("等待年龄确认超时，请在远程浏览器中打开入口页并完成确认后重试")
var ErrAgeRequired = errors.New("年龄确认未完成，请检查专用 Profile 的确认设置和站点提示")
var ErrDisconnected = errors.New("浏览器连接已断开，已保存的资料会在下次采集时跳过")

// JavDB includes hidden login forms on ordinary list and detail pages.
// Check rendered visibility before treating a password input as a login prompt.
const pageState = `(content) => {
	if (document.readyState === "loading") return false;
	const prompts = document.querySelectorAll('input[type=password], .rucaptcha-image, #challenge-running');
	if (Array.from(prompts).some(el => el.getClientRects().length &&
			el.checkVisibility({visibilityProperty: true, opacityProperty: true}))) return "manual";
	if (document.querySelector('.over18-modal.is-active')) return "age";
	return document.querySelector(content) ? "ready" : false;
}`

// Only follow the site's own affirmative link on an expected collection page.
// Never synthesize a URL or modify the profile's cookies.
const confirmAge = `(() => {
	if (location.origin !== "https://javdb.com" ||
		!/^\/(censored|v\/[a-zA-Z0-9_-]+)\/?$/.test(location.pathname)) return false;
	if ((` + pageState + `)("html") !== "age") return false;
	const links = document.querySelectorAll(".over18-modal.is-active a.button.is-success.is-large[href]");
	if (links.length !== 1) return false;
	const link = links[0];
	if (!link.getClientRects().length || !link.checkVisibility({visibilityProperty:true, opacityProperty:true}) ||
		link.matches('[aria-disabled=true], .is-disabled, [disabled]') || (link.target && link.target !== "_self")) return false;
	const url = new URL(link.href);
	const label = link.textContent.replace(/[\s,.，。]/g, "").toLowerCase();
	if (url.origin !== location.origin || url.pathname !== "/over18" ||
		url.searchParams.getAll("respond").join(",") !== "1" ||
		!["yesiam", "是我已满18岁", "是我已滿18歲"].includes(label)) return false;
	link.click();
	return true;
})()`

func (c Client) endpoint(ctx context.Context) (string, error) {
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
func (c Client) Open(ctx context.Context, onAge func(bool) error) (func(string, bool) (string, string, error), func(), error) {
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
	return func(raw string, detail bool) (string, string, error) {
		page, cancel := context.WithTimeout(tab, 35*time.Second)
		defer cancel()
		selector := ".movie-list>div>a.box, .movie-list .empty, .movie-list .no-results"
		if detail {
			selector = "#magnets-content .item a, #magnets-content .empty"
		}
		pageError := func() error {
			if tab.Err() != nil {
				return ErrDisconnected
			}
			return errors.New("页面加载失败或超时，请检查浏览器及页面结构")
		}
		if err := chromedp.Do(page, chromedp.Navigate(raw)); err != nil {
			return "", "", pageError()
		}
		state, err := chromedp.Run(page, chromedp.PollFunction[string](pageState,
			chromedp.WithPollingArgs(selector), chromedp.WithPollingTimeout(0)))
		if err != nil {
			return "", "", pageError()
		}
		if state == "age" {
			state, err = c.handleAge(tab, selector, onAge)
			if err != nil {
				return "", "", err
			}
		}
		if state == "manual" {
			return "", "", ErrManual
		}
		// Capture the URL and HTML together after any age-confirmation redirect.
		read, finish := context.WithTimeout(tab, 10*time.Second)
		defer finish()
		snapshot, err := chromedp.Run(read, chromedp.Evaluate[[2]string](
			"[location.href, document.documentElement.outerHTML]"))
		if err != nil {
			return "", "", pageError()
		}
		return snapshot[1], snapshot[0], nil
	}, closeAll, nil
}

func (c Client) handleAge(tab context.Context, selector string, onAge func(bool) error) (string, error) {
	if c.Config.AutoConfirmAge {
		// Click at most once. A navigation can destroy the evaluation context.
		clickCtx, cancel := context.WithTimeout(tab, 5*time.Second)
		clicked, err := chromedp.Run(clickCtx, chromedp.Evaluate[bool](confirmAge))
		cancel()
		if err == nil && !clicked {
			return "", ErrAgeRequired
		}
		return waitForAge(tab, selector, 30*time.Second)
	}
	if err := onAge(true); err != nil {
		return "", err
	}
	state, err := waitForAge(tab, selector, 3*time.Minute)
	if err != nil {
		return "", err
	}
	return state, onAge(false)
}

// Re-evaluate after navigation as the site may reload after confirmation.
func waitForAge(tab context.Context, selector string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(tab, timeout)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	expr := fmt.Sprintf("(%s)(%q) || 'loading'", pageState, selector)
	for {
		select {
		case <-ctx.Done():
			if tab.Err() != nil {
				return "", ErrDisconnected
			}
			return "", ErrAgeTimeout
		case <-ticker.C:
			state, err := chromedp.Run(ctx, chromedp.Evaluate[string](expr))
			if err == nil && (state == "ready" || state == "manual") {
				return state, nil
			}
		}
	}
}
