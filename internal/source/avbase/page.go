// Package avbase shares rendered page rules between work and talent lookups.
package avbase

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/nekoimi/get-magnet/internal/browser"
)

const state = `selector => {
  if (document.readyState === 'loading') return false;
  if (Array.from(document.querySelectorAll('input[type=password], #challenge-running, .g-recaptcha')).some(
    el => el.getClientRects().length && el.checkVisibility({visibilityProperty:true,opacityProperty:true}))) return 'manual';
  if (document.querySelector(selector)?.textContent.trim()) return 'ready';
  if (/too many requests|rate limit exceeded/i.test(document.body?.innerText || '')) return 'limited';
  return document.readyState === 'complete' ? 'unknown' : false;
}`

// Callers construct the URL from a work number, validated key or canonical actor name.
func Load(ctx context.Context, page browser.Page, raw string) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if page == nil {
		return "", "", errors.New("AVBase 需要配置远程浏览器")
	}
	valid := func(raw string) bool {
		u, err := url.Parse(raw)
		return err == nil && u.Scheme == "https" && u.Host == "www.avbase.net" && u.User == nil &&
			(u.Path == "/works" || strings.HasPrefix(u.Path, "/works/") || strings.HasPrefix(u.Path, "/talents/"))
	}
	if !valid(raw) {
		return "", "", errors.New("AVBase 页面地址无效")
	}
	html, final, err := page(raw, browser.Rules{Selector: "script#__NEXT_DATA__", State: state, CheckHTTP: true})
	if err != nil {
		return "", "", err
	}
	if !valid(final) {
		return "", "", browser.ErrManual
	}
	if len(html) > 5<<20 {
		return "", "", errors.New("AVBase 页面超过 5 MiB")
	}
	return html, final, nil
}
