package browser

import (
	"context"
	"errors"
	"sort"
	"testing"
	"testing/synctest"
	"time"
)

func TestPagePacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var client Client
		visit := func(raw string) {
			t.Helper()
			if err := client.pacer.wait(t.Context(), raw, 10*time.Second); err != nil {
				t.Fatal(err)
			}
		}
		start := time.Now()
		visit("https://javdb.com/censored")
		visit("data:text/html,test")
		visit("https://other.test/list")
		if time.Since(start) != 0 {
			t.Fatal("first visits and inline documents should not wait")
		}
		visit("https://javdb.com/v/test")
		visit("https://JAVDB.com/actors/test")
		if elapsed := time.Since(start); elapsed != 20*time.Second {
			t.Fatalf("successive pages must share the host budget: %v", elapsed)
		}
		// A slow page has already consumed the interval.
		time.Sleep(12 * time.Second)
		at := time.Now()
		visit("https://javdb.com/censored?page=2")
		if !time.Now().Equal(at) {
			t.Fatal("slow pages should not add another full interval")
		}
	})
}

func TestPagePacingCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var pacer pagePacer
		const raw = "https://javdb.com/v/test"
		if err := pacer.wait(t.Context(), raw, 10*time.Second); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := pacer.wait(ctx, raw, 10*time.Second); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected interruptible pacing, got %v", err)
		}
		if time.Since(start) != time.Second {
			t.Fatal("cancellation waited for the full page interval")
		}
		if err := pacer.wait(t.Context(), raw, 10*time.Second); err != nil {
			t.Fatal(err)
		}
		if time.Since(start) != 10*time.Second {
			t.Fatal("cancelled visits must not reserve a navigation slot")
		}
	})
}

func TestPagePacingConcurrentTabs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var pacer pagePacer
		visits := make(chan time.Time, 3)
		start := time.Now()
		for range 3 {
			go func() {
				if err := pacer.wait(t.Context(), "https://javdb.com/v/test", 10*time.Second); err != nil {
					t.Error(err)
				}
				visits <- time.Now()
			}()
		}
		var times []time.Time
		for range 3 {
			times = append(times, <-visits)
		}
		sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
		for i, at := range times {
			if elapsed := at.Sub(start); elapsed != time.Duration(i)*10*time.Second {
				t.Fatalf("concurrent tabs bypassed pacing: %v", times)
			}
		}
	})
}

func TestPageRateLimitCooldown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var client Client
		const raw = "https://javdb.com/v/test"
		client.pacer.limit(raw)
		start := time.Now()
		for _, page := range []string{raw, "https://javdb.com/censored", "https://javdb.com/actors/test"} {
			if err := client.pacer.wait(t.Context(), page, 10*time.Second); !errors.Is(err, ErrRateLimited) {
				t.Fatalf("cooldown should stop later batches on the same host: %v", err)
			}
		}
		if time.Since(start) != 0 {
			t.Fatal("cooling hosts should fail without holding up the queue")
		}
		if err := client.pacer.wait(t.Context(), "https://other.test/", 10*time.Second); err != nil {
			t.Fatalf("cooldown affected another host: %v", err)
		}
		time.Sleep(rateLimitCooldown - time.Second)
		if err := client.pacer.wait(t.Context(), raw, 10*time.Second); !errors.Is(err, ErrRateLimited) {
			t.Fatalf("cooldown expired too early: %v", err)
		}
		time.Sleep(time.Second)
		if err := client.pacer.wait(t.Context(), raw, 10*time.Second); err != nil {
			t.Fatalf("new task should be allowed after cooldown: %v", err)
		}
	})
}
