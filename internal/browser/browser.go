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
	"github.com/nekoimi/get-magnet/internal/config"
)

type Client struct{ Config config.Config }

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
func (c Client) Open(ctx context.Context) (func(string, bool) (string, string, error), func(), error) {
	setup, done := context.WithTimeout(ctx, 40*time.Second)
	defer done()
	ws, err := c.endpoint(setup)
	if err != nil {
		return nil, nil, err
	}
	allocator, disconnect := chromedp.NewRemoteAllocator(ctx, ws, chromedp.NoModifyURL)
	tab, closeTab := chromedp.NewContext(allocator)
	closeAll := func() { closeTab(); disconnect() }
	// The first Run owns the lifetime of the CDP connection.
	timeout := time.AfterFunc(20*time.Second, closeTab)
	err = chromedp.Run(tab)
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
		selector += ", input[type=password], .over18-modal.is-active, .rucaptcha-image, #challenge-running"
		var html, location string
		err := chromedp.Run(page, chromedp.Navigate(raw), chromedp.WaitReady(selector, chromedp.ByQuery), chromedp.Location(&location), chromedp.OuterHTML("html", &html, chromedp.ByQuery))
		if err != nil {
			return "", "", errors.New("页面加载失败或超时，请检查浏览器及页面结构")
		}
		return html, location, nil
	}, closeAll, nil
}
