package collect

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/store"
	"github.com/nekoimi/get-magnet/internal/translation"
	"github.com/robfig/cron/v3"
)

func (r *Runner) TranslationStatus() translation.Config {
	if r.Translation == nil {
		return translation.Config{}
	}
	return r.Translation.Current().Status()
}

func (s *Scheduler) SaveMaintenance(ctx context.Context, c model.Maintenance) error {
	c.Cron = strings.TrimSpace(c.Cron)
	if _, e := Preview(c.Cron); e != nil {
		return e
	}
	for _, n := range []int{c.FavoriteDays, c.RegularDays, c.IncompleteDays, c.MissingDays, c.RetryDays} {
		if n < 1 || n > 365 {
			return errors.New("维护间隔须为 1 到 365 天")
		}
	}
	if c.Limit < 1 || c.Limit > 500 {
		return errors.New("每批维护人数须为 1 到 500 人")
	}
	if c.Enabled && !c.AVBase && !c.Wiki && !c.Translate {
		return errors.New("请选择档案来源或开启自动翻译")
	}
	if c.Enabled && c.AVBase && (s.Runner.NoImageBrowser || s.Runner.Browser == nil) {
		return errors.New("AVBase 需要配置远程浏览器")
	}
	if c.Enabled && c.Translate && !s.Runner.TranslationStatus().Enabled {
		return translation.ErrDisabled
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.Runner.DB.SaveMaintenance(ctx, c); e != nil {
		return e
	}
	return s.scheduleMaintenance(c)
}

func (s *Scheduler) scheduleMaintenance(c model.Maintenance) error {
	if s.maintenance != 0 {
		s.clock.Remove(s.maintenance)
		s.maintenance = 0
	}
	if !c.Enabled {
		return nil
	}
	var entry cron.EntryID
	var err error
	entry, err = s.clock.AddFunc(c.Cron, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.maintenance != entry {
			return
		}
		if _, e := s.Runner.EnqueueMaintenance(s.Runner.Parent, "schedule", 0); e != nil {
			log.Print(e)
		}
	})
	s.maintenance = entry
	return err
}

func (r *Runner) EnqueueMaintenance(ctx context.Context, trigger string, discoveryRun int64) (int64, error) {
	c, e := r.DB.Maintenance(ctx)
	if e != nil {
		return 0, e
	}
	if !c.Enabled || (trigger == "discovery" && !c.OnDiscovery) {
		if trigger == "manual" {
			return 0, errors.New("请先启用并保存自动维护")
		}
		return 0, nil
	}
	c.Translate = c.Translate && r.TranslationStatus().Enabled
	if c.AVBase && (r.NoImageBrowser || r.Browser == nil) {
		c.AVBase, c.Wiki = false, false
		if !c.Translate {
			return 0, errors.New("AVBase 需要配置远程浏览器")
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e = r.Parent.Err(); e != nil {
		return 0, e
	}
	id, e := r.DB.EnqueueMaintenance(ctx, c, trigger, discoveryRun)
	if e == nil && id != 0 {
		r.startLocked()
	}
	return id, e
}

// Re-evaluate scope and due dates when work reaches the front of the queue.
func (r *Runner) due(ctx context.Context, id int64, trigger string) (map[string]bool, error) {
	c, e := r.DB.Maintenance(ctx)
	if e != nil || !c.Enabled || (trigger == "discovery" && !c.OnDiscovery) {
		return nil, e
	}
	c.Translate = c.Translate && r.TranslationStatus().Enabled
	if c.AVBase && (r.NoImageBrowser || r.Browser == nil) {
		c.AVBase, c.Wiki = false, false
	}
	status, e := r.DB.MaintenanceStatus(ctx, id, c)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil || !status.Eligible {
		return nil, e
	}
	due := map[string]bool{}
	for _, a := range status.Attempts {
		if a.Next != nil && a.Due {
			due[a.Provider] = true
		}
	}
	return due, nil
}

func (r *Runner) EnqueueTranslation(ctx context.Context, id int64) (int64, error) {
	if !r.TranslationStatus().Enabled {
		return 0, translation.ErrDisabled
	}
	return r.queueTranslation(ctx, id, "manual")
}

func (r *Runner) queueTranslation(ctx context.Context, id int64, trigger string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.Parent.Err(); e != nil {
		return 0, e
	}
	run, e := r.DB.EnqueueTranslation(ctx, id, trigger)
	if e == nil {
		r.startLocked()
	}
	return run, e
}

// An edit or confirmed binding is already committed. A translation outage must
// not make the client retry the successful edit.
func (r *Runner) AfterBiography(ctx context.Context, id int64) {
	if !r.TranslationStatus().Enabled {
		return
	}
	due, e := r.due(ctx, id, "change")
	if e == nil && due["translation"] {
		_, e = r.queueTranslation(ctx, id, "change")
	}
	if e != nil {
		log.Printf("演员 #%d 中文简介入队失败: %v", id, e)
	}
}

func (r *Runner) translate(ctx context.Context, id int64, run *model.Run) error {
	// A manually started batch still follows the automatic translation policy.
	if run.Kind != "profile_translation" || run.Trigger != "manual" {
		due, e := r.due(ctx, id, run.Trigger)
		if e != nil {
			return e
		}
		if !due["translation"] {
			return store.ErrNoTranslation
		}
	}
	if !r.TranslationStatus().Enabled {
		return translation.ErrDisabled
	}
	src, e := r.DB.TranslationSource(ctx, id)
	if e != nil {
		return e
	}
	client := r.Translation.Current()
	value, e := client.Translate(ctx, src)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e == nil && len([]rune(value)) > 4000 {
		e = errors.New("中文简介超过 4000 字，已保留原内容")
	}
	return r.DB.FinishTranslation(ctx, id, src, value, client.Status().Model, e)
}
