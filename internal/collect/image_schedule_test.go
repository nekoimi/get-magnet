package collect

import (
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/model"
)

func TestReplaceImageSchedule(t *testing.T) {
	s := NewScheduler(nil)
	c := model.DefaultImageSettings()
	update := func(n int) {
		t.Helper()
		if err := s.scheduleImages(c); err != nil {
			t.Fatal(err)
		}
		if got := len(s.clock.Entries()); got != n {
			t.Fatalf("got %d entries want %d", got, n)
		}
	}
	update(0)
	c.Enabled = true
	update(1)
	old := s.clock.Entry(s.images)
	local := time.FixedZone("Asia/Shanghai", 8*3600)
	midnight := time.Date(2026, 12, 15, 0, 0, 0, 0, local)
	if !old.Schedule.Next(midnight).Equal(midnight.Add(3 * time.Hour)) {
		t.Fatal("unexpected default time")
	}
	c.Cron = "30 6 * * *"
	update(1)
	if s.images == old.ID || !s.clock.Entry(s.images).Schedule.Next(midnight).Equal(midnight.Add(390*time.Minute)) {
		t.Fatal("schedule not replaced")
	}
	// A dispatch already handed off by the clock must be ignored after replacement.
	old.Job.Run()
	active := s.clock.Entry(s.images)
	c.Enabled = false
	update(0)
	active.Job.Run()
}
