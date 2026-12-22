package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const startupTimeout = 60 * time.Second

func (c *Client) configured() bool {
	return c.Config.Manager != "" && c.Config.Profile != ""
}

func (c *Client) manager(ctx context.Context, method, path string) ([]byte, int, error) {
	if !c.configured() {
		return nil, 0, errors.New("未配置远程浏览器，请设置 CLOAK_MANAGER_URL 和 CLOAK_PROFILE_ID")
	}
	base := c.Config.Manager + "/api/profiles/" + url.PathEscape(c.Config.Profile)
	req, err := http.NewRequestWithContext(ctx, method, base+path, nil)
	if err != nil {
		return nil, 0, errors.New("浏览器管理器地址无效")
	}
	if c.Config.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Config.Token)
	}
	client := c.http
	if client == nil {
		client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, errors.New("无法连接浏览器管理器")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 128<<10))
	if err != nil {
		if ctx.Err() != nil {
			return nil, res.StatusCode, ctx.Err()
		}
		return nil, res.StatusCode, errors.New("无法读取浏览器管理器响应")
	}
	return data, res.StatusCode, nil
}

func (c *Client) endpoint(ctx context.Context) (string, error) {
	launched := false
	for {
		data, status, err := c.manager(ctx, http.MethodGet, "/cdp/json/version")
		if err != nil {
			return "", err
		}
		switch status {
		case http.StatusOK:
			var result struct {
				WS string `json:"webSocketDebuggerUrl"`
			}
			if json.Unmarshal(data, &result) != nil || result.WS == "" {
				return "", errors.New("浏览器未返回 CDP 地址")
			}
			return result.WS, nil
		case http.StatusNotFound, http.StatusBadGateway, http.StatusServiceUnavailable:
			// A stopped profile returns 404; a starting profile may return 502.
		default:
			return "", fmt.Errorf("浏览器管理器返回 HTTP %d", status)
		}
		if !launched {
			_, status, err = c.manager(ctx, http.MethodPost, "/launch")
			if err != nil {
				return "", err
			}
			if status/100 != 2 && status != http.StatusConflict {
				return "", fmt.Errorf("浏览器启动失败（HTTP %d）", status)
			}
			launched = true
		} else {
			timer := time.NewTimer(time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", ctx.Err()
			case <-timer.C:
			}
		}
	}
}

func (c *Client) stopProfile(ctx context.Context) error {
	_, status, err := c.manager(ctx, http.MethodPost, "/stop")
	if err != nil {
		return err
	}
	// The profile may already have been stopped by the operator or Manager.
	if status/100 != 2 && status != http.StatusNotFound {
		return fmt.Errorf("浏览器停止失败（HTTP %d）", status)
	}
	return nil
}
