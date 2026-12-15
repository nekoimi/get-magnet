package collect

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/robfig/cron/v3"
)

type Scheduler struct {
	Runner      *Runner
	clock       *cron.Cron
	maintenance cron.EntryID
	images      cron.EntryID
	mu          sync.Mutex
	entries     map[int64]cron.EntryID
}

func NewScheduler(r *Runner) *Scheduler {
	return &Scheduler{Runner: r, clock: cron.New(cron.WithLocation(time.FixedZone("Asia/Shanghai", 8*3600))), entries: make(map[int64]cron.EntryID)}
}

func Preview(spec string) ([]time.Time, error) {
	if len(strings.Fields(spec)) != 5 || len(spec) > 160 {
		return nil, errors.New("请填写五段 Cron 表达式")
	}
	schedule, e := cron.ParseStandard(spec)
	if e != nil {
		return nil, errors.New("Cron 表达式无效")
	}
	next := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	times := []time.Time{}
	for range 3 {
		next = schedule.Next(next)
		if next.IsZero() {
			return nil, errors.New("该周期没有可用的执行时间")
		}
		times = append(times, next)
	}
	return times, nil
}

func (s *Scheduler) Start() error {
	tasks, e := s.Runner.DB.Tasks(s.Runner.Parent)
	if e != nil {
		return e
	}
	for _, t := range tasks {
		if e = s.refresh(t); e != nil {
			return e
		}
	}
	c, e := s.Runner.DB.Maintenance(s.Runner.Parent)
	if e != nil {
		return e
	}
	if e = s.scheduleMaintenance(c); e != nil {
		return e
	}
	images, e := s.Runner.DB.ImageSettings(s.Runner.Parent)
	if e != nil {
		return e
	}
	if e = s.scheduleImages(images); e != nil {
		return e
	}
	if s.Runner.Media != nil {
		s.Runner.Media.FaceCrop.Store(images.FaceCrop)
		if images.Gfriends {
			if _, err := s.Runner.prepareIndex(s.Runner.Parent); err != nil {
				log.Print(err)
			}
		}
		_, e = s.clock.AddFunc("15 2 * * *", func() {
			ctx := s.Runner.Parent
			if c, err := s.Runner.DB.ImageSettings(ctx); err == nil && c.Gfriends && c.GfriendsDaily {
				if _, err = s.Runner.QueueIndex(ctx, "schedule"); err != nil {
					log.Print(err)
				}
			}
		})
		if e != nil {
			return e
		}
	}
	s.clock.Start()
	return nil
}

func (s *Scheduler) Stop() { <-s.clock.Stop().Done() }

// Take one snapshot for the list instead of querying cron once per task.
func (s *Scheduler) SetNextRuns(tasks []model.Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[cron.EntryID]time.Time, len(s.entries))
	for _, entry := range s.clock.Entries() {
		next[entry.ID] = entry.Next
	}
	for i := range tasks {
		if at, ok := next[s.entries[tasks[i].ID]]; ok {
			tasks[i].Next = &at
		}
	}
}

func (s *Scheduler) Next(id int64) *time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.entries[id]; ok {
		n := s.clock.Entry(entry).Next
		return &n
	}
	return nil
}

func (s *Scheduler) refresh(t model.Task) error {
	if entry, ok := s.entries[t.ID]; ok {
		s.clock.Remove(entry)
		delete(s.entries, t.ID)
	}
	if !t.Enabled {
		return nil
	}
	var entry cron.EntryID
	var e error
	entry, e = s.clock.AddFunc(t.Cron, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.entries[t.ID] != entry {
			return
		}
		if _, _, err := s.run(s.Runner.Parent, t.ID, "schedule"); err != nil {
			log.Print(err)
		}
	})
	if e == nil {
		s.entries[t.ID] = entry
	}
	return e
}

func (s *Scheduler) Run(ctx context.Context, id int64) (int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run(ctx, id, "manual")
}

func (s *Scheduler) run(ctx context.Context, id int64, trigger string) (int64, bool, error) {
	t, e := s.Runner.DB.Task(ctx, id)
	if e != nil {
		return 0, false, e
	}
	if trigger == "schedule" && !t.Enabled {
		return 0, false, nil
	}
	return s.Runner.Enqueue(ctx, t, trigger)
}

func (s *Scheduler) Delete(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.Runner.DB.DeleteTask(ctx, id); e != nil {
		return e
	}
	return s.refresh(model.Task{ID: id})
}

func (s *Scheduler) Toggle(ctx context.Context, id int64, enabled bool) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, e := s.Runner.DB.Task(ctx, id)
	if e != nil {
		return 0, e
	}
	t.Enabled = enabled
	return s.save(ctx, t)
}

func (s *Scheduler) Save(ctx context.Context, t model.Task) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save(ctx, t)
}

func (s *Scheduler) save(ctx context.Context, t model.Task) (int64, error) {
	t.Name = strings.TrimSpace(t.Name)
	t.Cron = strings.TrimSpace(t.Cron)
	if t.Name == "" || len([]rune(t.Name)) > 100 || len([]rune(t.Remark)) > 500 {
		return 0, errors.New("请填写任务名称（最多 100 字），备注不超过 500 字")
	}
	entry, pages, e := s.Runner.Validate(Request{CategoryMode: t.CategoryMode, Source: t.Source, CategoryID: t.CategoryID, URL: t.URL, Pages: t.Pages})
	if e != nil {
		return 0, e
	}
	if t.Enabled || t.Cron != "" {
		if _, e = Preview(t.Cron); e != nil {
			return 0, e
		}
	}
	t.CategoryMode, t.CategoryID, e = s.Runner.resolveCategory(ctx, t.Source, t.CategoryMode, t.CategoryID)
	if e != nil {
		return 0, e
	}
	t.URL, t.Pages = entry.URL, pages
	t.ID, e = s.Runner.DB.SaveTask(ctx, t)
	if e != nil {
		return 0, e
	}
	return t.ID, s.refresh(t)
}

func (s *Scheduler) FavoriteTasks(ctx context.Context, kind string, req Request) (int, int, error) {
	src, e := s.Runner.Sources.Get(req.Source)
	if e != nil {
		return 0, 0, e
	}
	if kind == "series" && !src.Info().SeriesTasks {
		return 0, 0, errors.New("该来源不支持系列采集")
	}
	req.CategoryMode, req.CategoryID, e = s.Runner.resolveCategory(ctx, req.Source, req.CategoryMode, req.CategoryID)
	if e != nil {
		return 0, 0, e
	}
	if req.Pages < 1 || req.Pages > 20 {
		return 0, 0, errors.New("请选择分类并填写 1 到 20 的页数")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Runner.DB.FavoriteTasks(ctx, kind, req.Source, req.CategoryMode, req.CategoryID, req.Pages, func(raw string) bool {
		entry, err := src.Validate(raw)
		return err == nil && entry.Kind == kind && entry.URL == raw
	})
}
