package collect

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/robfig/cron/v3"
)

func (s *Scheduler) SaveImageSettings(ctx context.Context, c model.ImageSettings) error {
	c.Cron = strings.TrimSpace(c.Cron)
	if _, e := Preview(c.Cron); e != nil && (c.Enabled || c.Cron != "") {
		return e
	}
	if e := c.Validate(); e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.Runner.DB.SaveImageSettings(ctx, c); e != nil {
		return e
	}
	if s.Runner.Media != nil {
		s.Runner.Media.FaceCrop.Store(c.FaceCrop)
		if c.Gfriends {
			s.Runner.GF.Load(s.Runner.Media.Root)
		}
	}
	return s.scheduleImages(c)
}

func (s *Scheduler) scheduleImages(c model.ImageSettings) error {
	if s.images != 0 {
		s.clock.Remove(s.images)
		s.images = 0
	}
	if !c.Enabled {
		return nil
	}
	var entry cron.EntryID
	var e error
	entry, e = s.clock.AddFunc(c.Cron, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.images != entry {
			return
		}
		if _, err := s.Runner.MaintainImages(s.Runner.Parent, "schedule"); err != nil {
			log.Printf("图片维护未启动: %v", err)
		}
	})
	if e == nil {
		s.images = entry
	}
	return e
}

func (r *Runner) MaintainImages(ctx context.Context, trigger string) ([]int64, error) {
	if r.Media == nil {
		return nil, errors.New("图片存储未配置")
	}
	if err := r.checkImageVolume(ctx); err != nil {
		return nil, err
	}
	if _, err := r.prepareIndex(ctx); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.Parent.Err(); e != nil {
		return nil, e
	}
	jobs, e := r.DB.EnqueueImageMaintenance(ctx, trigger, !r.NoImageBrowser, time.Now())
	if e == nil && len(jobs) > 0 {
		r.startLocked()
	}
	return jobs, e
}
