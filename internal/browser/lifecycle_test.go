package browser

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nekoimi/get-magnet/internal/config"
)

type managerTransport func(*http.Request) (*http.Response, error)

func (f managerTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type managerFixture struct {
	running                   bool
	launches, stops, versions int
	launchStatus, stopStatus  int
	notReady                  int
	beforeStop                func()
}

func (f *managerFixture) client(t *testing.T) *Client {
	t.Helper()
	c := NewClient(config.Config{Manager: "http://manager.test", Profile: "test", Token: "manager-test-token"})
	c.http = &http.Client{Transport: managerTransport(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "Bearer manager-test-token" {
			t.Error("missing Manager credentials")
		}
		status, body := http.StatusOK, `{}`
		switch req.Method + " " + req.URL.Path {
		case "GET /api/profiles/test/cdp/json/version":
			f.versions++
			switch {
			case !f.running:
				status = http.StatusNotFound
			case f.notReady > 0:
				f.notReady--
				status = http.StatusBadGateway
			default:
				body = `{"webSocketDebuggerUrl":"ws://browser.test/cdp"}`
			}
		case "POST /api/profiles/test/launch":
			f.launches++
			if f.launchStatus != 0 {
				status = f.launchStatus
			}
			if status/100 == 2 || status == http.StatusConflict {
				f.running = true
			}
		case "POST /api/profiles/test/stop":
			f.stops++
			if f.beforeStop != nil {
				f.beforeStop()
			}
			if f.stopStatus != 0 {
				status = f.stopStatus
			} else if !f.running {
				status = http.StatusNotFound
			}
			if status/100 == 2 || status == http.StatusNotFound {
				f.running = false
			}
		default:
			t.Errorf("unexpected Manager operation: %s %s", req.Method, req.URL.Path)
			status = http.StatusNotFound
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	return c
}

func acquireProfile(t *testing.T, c *Client) func() {
	t.Helper()
	ws, release, err := c.acquire(t.Context())
	if err != nil || ws != "ws://browser.test/cdp" || release == nil {
		t.Fatalf("cannot acquire profile: %q, %v", ws, err)
	}
	return release
}

func shutdownProfile(t *testing.T, c *Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := c.Shutdown(ctx); err != nil {
		t.Error(err)
	}
}

func TestProfileIdleLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{}
		c := f.client(t)
		defer shutdownProfile(t, c)
		if f.launches != 0 || f.versions != 0 {
			t.Fatal("constructing the client must not start a browser")
		}
		release := acquireProfile(t, c)
		if f.launches != 1 {
			t.Fatal("a stopped browser must be started on first use")
		}
		// Active tasks, including waits for operator input, have no idle deadline.
		time.Sleep(20 * time.Minute)
		if f.stops != 0 {
			t.Fatal("an active session was stopped")
		}
		release()
		release() // Cleanup must be idempotent.
		time.Sleep(14 * time.Minute)
		release = acquireProfile(t, c)
		if f.launches != 1 || f.stops != 0 {
			t.Fatal("successive batches should reuse the running profile")
		}
		time.Sleep(2 * time.Minute) // Beyond the old idle deadline.
		if f.stops != 0 {
			t.Fatal("the previous idle callback stopped a new session")
		}
		release()
		time.Sleep(15*time.Minute - time.Nanosecond)
		if f.stops != 0 {
			t.Fatal("profile stopped before 15 idle minutes")
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if f.stops != 1 || f.running {
			t.Fatal("profile was not stopped after 15 idle minutes")
		}
		release = acquireProfile(t, c)
		if f.launches != 2 || !f.running {
			t.Fatal("a new batch must restart the stopped profile")
		}
		release()
	})
}

func TestProfileMultipleSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{running: true}
		c := f.client(t)
		defer shutdownProfile(t, c)
		first, second := acquireProfile(t, c), acquireProfile(t, c)
		first()
		time.Sleep(16 * time.Minute)
		if f.stops != 0 || f.launches != 0 {
			t.Fatal("profile must remain running while any session is active")
		}
		second()
		time.Sleep(15 * time.Minute)
		synctest.Wait()
		if f.stops != 1 {
			t.Fatal("idle countdown should begin after the last session closes")
		}
	})
}

func TestProfileStartupCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{running: true}
		c := f.client(t)
		defer shutdownProfile(t, c)
		time.Sleep(15 * time.Minute)
		synctest.Wait()
		if f.stops != 1 || f.running || f.launches != 0 {
			t.Fatal("an orphaned dedicated profile should be reclaimed without launching")
		}
	})
}

func TestProfileStartupReadiness(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusConflict} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &managerFixture{launchStatus: status, notReady: 3}
				c := f.client(t)
				defer shutdownProfile(t, c)
				start := time.Now()
				release := acquireProfile(t, c)
				release()
				if f.launches != 1 || time.Since(start) != 3*time.Second {
					t.Fatal("startup should wait for CDP without repeating launch requests")
				}
			})
		})
	}
}

func TestProfileFailedStartupCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{notReady: 1000}
		c := f.client(t)
		defer shutdownProfile(t, c)
		ctx, cancel := context.WithTimeout(t.Context(), startupTimeout)
		defer cancel()
		_, release, err := c.acquire(ctx)
		if !errors.Is(err, context.DeadlineExceeded) || release != nil || f.launches != 1 {
			t.Fatalf("expected bounded startup: %v", err)
		}
		time.Sleep(15 * time.Minute)
		synctest.Wait()
		if f.stops != 1 || f.running {
			t.Fatal("a browser started during failed setup must still be reclaimed")
		}
	})
}

func TestProfileIdleStopRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{running: true, stopStatus: http.StatusServiceUnavailable}
		c := f.client(t)
		time.Sleep(15 * time.Minute)
		synctest.Wait()
		if f.stops != 1 {
			t.Fatal("expected first stop attempt at idle timeout")
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if f.stops != 3 {
			t.Fatalf("expected three bounded attempts, got %d", f.stops)
		}
		time.Sleep(time.Hour)
		if f.stops != 3 {
			t.Fatal("idle stop must not retry forever")
		}
		f.stopStatus = http.StatusOK
		shutdownProfile(t, c)
	})
}

func TestProfileAcquireDuringStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stopping, proceed := make(chan struct{}), make(chan struct{})
		f := &managerFixture{running: true, beforeStop: func() { close(stopping); <-proceed }}
		c := f.client(t)
		defer shutdownProfile(t, c)
		time.Sleep(15 * time.Minute)
		<-stopping
		// Waiting for an in-flight stop remains cancellable.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, _, err := c.acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("waiting acquisition ignored cancellation: %v", err)
		}
		acquired := make(chan func(), 1)
		go func() { acquired <- acquireProfile(t, c) }()
		synctest.Wait()
		if f.launches != 0 {
			t.Fatal("new launch raced an in-flight stop")
		}
		close(proceed)
		release := <-acquired
		if f.stops != 1 || f.launches != 1 || !f.running {
			t.Fatal("new session should start after the previous stop finishes")
		}
		f.beforeStop = nil
		release()
	})
}

func TestProfileShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{}
		c := f.client(t)
		release := acquireProfile(t, c)
		if err := c.Shutdown(t.Context()); err == nil || f.stops != 0 {
			t.Fatal("shutdown must not stop active sessions")
		}
		release()
		shutdownProfile(t, c)
		shutdownProfile(t, c)
		time.Sleep(time.Hour)
		if f.stops != 1 {
			t.Fatal("shutdown must cancel delayed cleanup and be idempotent")
		}
		if _, _, err := c.acquire(t.Context()); err == nil || f.launches != 1 {
			t.Fatal("a closed client must not restart the browser")
		}
	})
}

func TestProfileShutdownAlreadyStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{}
		c := f.client(t)
		shutdownProfile(t, c)
		if f.stops != 1 || f.launches != 0 {
			t.Fatal("an already stopped profile should be an idempotent success")
		}
	})
}

func TestProfileStopRetryCancelledByNewTask(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{running: true, stopStatus: http.StatusServiceUnavailable}
		c := f.client(t)
		defer shutdownProfile(t, c)
		time.Sleep(15 * time.Minute)
		synctest.Wait()
		release := acquireProfile(t, c)
		f.stopStatus = http.StatusOK
		time.Sleep(2 * time.Minute)
		if f.stops != 1 {
			t.Fatal("an old stop retry must not interrupt an active session")
		}
		release()
		time.Sleep(15 * time.Minute)
		synctest.Wait()
		if f.stops != 2 {
			t.Fatal("new task should reset the full idle timeout")
		}
	})
}

func TestProfileShutdownWaitIsBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &managerFixture{running: true}
		c := f.client(t)
		c.http = &http.Client{Transport: managerTransport(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		})}
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := c.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("shutdown did not honor its own cleanup deadline: %v", err)
		}
		if time.Since(start) != 5*time.Second {
			t.Fatal("shutdown ignored its deadline")
		}
		// Even failed shutdown must invalidate the idle callback.
		time.Sleep(time.Hour)
		if f.stops != 0 {
			t.Fatal("idle cleanup remained scheduled after shutdown")
		}
	})
}

func TestProfileMissingConfiguration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := NewClient(config.Config{})
		if _, _, err := c.acquire(t.Context()); err == nil {
			t.Fatal("unconfigured browser unexpectedly acquired a session")
		}
		if c.life.timer != nil {
			t.Fatal("unconfigured clients must not schedule Manager requests")
		}
		shutdownProfile(t, c)
	})
}
