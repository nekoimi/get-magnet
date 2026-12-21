package browser

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"
)

const rateLimitCooldown = 15 * time.Minute

type pageTiming struct {
	next, limitedUntil time.Time
}

// One Client owns the shared profile's navigation budget across batch tabs.
type pagePacer struct {
	mu    sync.Mutex
	hosts map[string]pageTiming
}

func pageHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func (p *pagePacer) wait(ctx context.Context, raw string, interval time.Duration) error {
	host := pageHost(raw)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if host == "" {
			return nil
		}
		p.mu.Lock()
		now := time.Now()
		timing := p.hosts[host]
		if now.Before(timing.limitedUntil) {
			p.mu.Unlock()
			return ErrRateLimited
		}
		delay := timing.next.Sub(now)
		if delay <= 0 {
			if p.hosts == nil {
				p.hosts = make(map[string]pageTiming)
			}
			timing.next = now.Add(interval)
			p.hosts[host] = timing
			p.mu.Unlock()
			return nil
		}
		p.mu.Unlock()
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (p *pagePacer) limit(raw string) {
	host := pageHost(raw)
	if host == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hosts == nil {
		p.hosts = make(map[string]pageTiming)
	}
	timing := p.hosts[host]
	timing.limitedUntil = time.Now().Add(rateLimitCooldown)
	p.hosts[host] = timing
}
