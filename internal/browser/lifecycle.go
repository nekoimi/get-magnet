package browser

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/nekoimi/get-magnet/internal/config"
)

const (
	idleTimeout = 15 * time.Minute
	stopTimeout = 15 * time.Second
	stopRetry   = time.Minute
	maxStops    = 3
)

// All fields are protected by gate. Manager launch/stop operations share the
// same gate so an old idle callback cannot stop a newly acquired session.
type lifecycle struct {
	once       sync.Once
	gate       chan struct{}
	active     int
	managed    bool
	closed     bool
	timer      *time.Timer
	generation uint64
	attempts   int
}

// NewClient manages one dedicated profile, including a browser left running by
// a previous service process. Construction schedules cleanup without launching.
func NewClient(cfg config.Config) *Client {
	c := &Client{Config: cfg}
	if c.configured() {
		_ = c.life.lock(context.Background())
		c.life.managed = true
		c.scheduleIdle(idleTimeout)
		c.life.unlock()
	}
	return c
}

func (l *lifecycle) lock(ctx context.Context) error {
	l.once.Do(func() { l.gate = make(chan struct{}, 1) })
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case l.gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			l.unlock()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *lifecycle) unlock() { <-l.gate }

func (l *lifecycle) cancelIdle() {
	l.generation++
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
}

func (c *Client) acquire(ctx context.Context) (string, func(), error) {
	if err := c.life.lock(ctx); err != nil {
		return "", nil, err
	}
	defer c.life.unlock()
	if c.life.closed {
		return "", nil, errors.New("浏览器客户端已关闭")
	}
	c.life.cancelIdle()
	c.life.attempts = 0
	// A launch request can start the browser even if its response is lost.
	// Arrange cleanup for failed setup as well as successful sessions.
	c.life.managed = c.configured()
	ws, err := c.endpoint(ctx)
	if err != nil {
		if c.life.active == 0 && c.life.managed {
			c.scheduleIdle(idleTimeout)
		}
		return "", nil, err
	}
	c.life.active++
	var once sync.Once
	release := func() {
		once.Do(func() {
			_ = c.life.lock(context.Background())
			defer c.life.unlock()
			c.life.active--
			if c.life.active == 0 && !c.life.closed {
				c.scheduleIdle(idleTimeout)
			}
		})
	}
	return ws, release, nil
}

// Called with gate held. Generation checks also invalidate callbacks which
// fired before cancellation but are still waiting for an in-flight operation.
func (c *Client) scheduleIdle(delay time.Duration) {
	c.life.cancelIdle()
	generation := c.life.generation
	c.life.timer = time.AfterFunc(delay, func() {
		ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
		defer cancel()
		if err := c.life.lock(ctx); err != nil {
			return
		}
		defer c.life.unlock()
		if c.life.closed || c.life.active != 0 || c.life.generation != generation || !c.life.managed {
			return
		}
		c.life.timer = nil
		c.life.attempts++
		if err := c.stopProfile(ctx); err != nil {
			log.Printf("空闲浏览器回收失败（%d/%d）: %v", c.life.attempts, maxStops, err)
			if c.life.attempts < maxStops {
				c.scheduleIdle(stopRetry)
			}
			return
		}
		c.life.managed = false
		c.life.attempts = 0
		log.Print("专用浏览器空闲 15 分钟，已停止 Profile")
	})
}

// Shutdown is called after all runner tasks have released their sessions.
// Its context must be independent of the cancelled application context.
func (c *Client) Shutdown(ctx context.Context) error {
	if err := c.life.lock(ctx); err != nil {
		return err
	}
	defer c.life.unlock()
	if c.life.active != 0 {
		return errors.New("仍有任务正在使用浏览器")
	}
	c.life.closed = true
	c.life.cancelIdle()
	if !c.life.managed {
		return nil
	}
	if err := c.stopProfile(ctx); err != nil {
		return err
	}
	c.life.managed = false
	return nil
}
