package profile

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source/avbase"
)

var ErrUnavailable = errors.New("档案来源暂不可用，请稍后重试")

type Site struct {
	Key, Label, base string
	parse            func(io.Reader, string) ([]model.ProfileSource, error)
}

func Resolve(key string) (Site, error) {
	switch key {
	case "", model.AVBase:
		return Site{model.AVBase, "AVBase", "https://www.avbase.net/talents/", parse}, nil
	case model.Wikipedia:
		return Site{model.Wikipedia, "日文维基百科", "https://ja.wikipedia.org/wiki/", parseWiki}, nil
	default:
		return Site{}, errors.New("不支持的档案来源")
	}
}

func (s Site) URL(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\?#%") || strings.IndexFunc(name, unicode.IsControl) >= 0 || len([]rune(name)) > 120 {
		return ""
	}
	if s.Key == model.Wikipedia {
		if strings.ContainsAny(name, ":[]{}|<>") {
			return ""
		}
		name = strings.ReplaceAll(name, " ", "_")
	}
	return s.base + url.PathEscape(name)
}

func (s Site) Canonical(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && u.Scheme == "https" && u.User == nil && u.Host != "" && u.Opaque == "" {
		path := "https://" + u.Host + u.Path
		if strings.HasPrefix(path, s.base) {
			if v := s.URL(strings.TrimSuffix(strings.TrimPrefix(path, s.base), "/")); v != "" {
				return v, nil
			}
		}
	}
	return "", fmt.Errorf("请输入 %s 下的演员地址", s.base)
}

// The single queue worker serializes requests, including redirects and retries.
type Client struct{ last time.Time }

func (a *Client) Lookup(ctx context.Context, site Site, raw string, page browser.Page) ([]model.ProfileSource, error) {
	path, err := site.Canonical(raw)
	if err != nil {
		return nil, err
	}
	if site.Key == model.AVBase {
		html, final, err := avbase.Load(ctx, page, path)
		if errors.Is(err, browser.HTTPError(http.StatusNotFound)) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("AVBase 演员档案 · %w", err)
		}
		path, err = site.Canonical(final)
		if err != nil {
			return nil, err
		}
		return site.parse(strings.NewReader(html), path)
	}
	client := http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	retried := false
	for redirects := 0; redirects <= 2; {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Until(a.last.Add(3 * time.Second))):
		}
		a.last = time.Now()
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		if e != nil {
			return nil, e
		}
		req.Header.Set("User-Agent", "get-magnet/1.0 (https://github.com/nekoimi/get-magnet; actor profile lookup)")
		res, e := client.Do(req)
		if e != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			var certErr *tls.CertificateVerificationError
			if errors.As(e, &certErr) {
				return nil, fmt.Errorf("%w：无法验证站点证书，请检查系统 CA 证书", ErrUnavailable)
			}
			if !retried {
				retried = true
				continue
			}
			var ne net.Error
			if errors.As(e, &ne) && ne.Timeout() {
				return nil, fmt.Errorf("%w：访问超时", ErrUnavailable)
			}
			return nil, fmt.Errorf("%w：网络请求失败，请检查服务端网络", ErrUnavailable)
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
		}
		switch res.StatusCode {
		case 404:
			return nil, nil
		case 301, 302, 307, 308:
			redirects++
			next, e := res.Location()
			if e != nil {
				return nil, errors.New("档案站点跳转地址不受支持")
			}
			path, e = site.Canonical(next.String())
			if e != nil {
				return nil, errors.New("档案站点跳转地址不受支持")
			}
			continue
		case 200:
			defer res.Body.Close()
			return site.parse(res.Body, path)
		default:
			return nil, fmt.Errorf("%w（HTTP %d）", ErrUnavailable, res.StatusCode)
		}
	}
	return nil, errors.New("档案站点跳转地址不受支持")
}
