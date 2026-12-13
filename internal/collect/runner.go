package collect

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/store"
)

type Browser interface {
	Open(context.Context, func(bool) error) (func(string, bool) (string, string, error), func(), error)
}

type Runner struct {
	DB      store.Store
	Browser Browser
	Parent  context.Context
	mu      sync.Mutex
	id      int64
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

type Request struct {
	URL   string `json:"url"`
	Pages int    `json:"pages"`
}

func (r *Runner) Start(req Request, trigger string) (int64, bool, error) {
	if req.URL == "" {
		req.URL = Default
	}
	entry, detail, err := Entry(req.URL)
	if err != nil {
		return 0, false, err
	}
	if req.Pages == 0 {
		req.Pages = 3
	}
	if req.Pages < 1 || req.Pages > 20 {
		return 0, false, errors.New("采集页数应为 1 到 20")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		return r.id, false, nil
	}
	ctx, cancel := context.WithCancel(r.Parent)
	run := store.Run{Entry: entry, Status: "running", Trigger: trigger, Errors: []string{}}
	if err = r.DB.BeginRun(ctx, &run); err != nil {
		cancel()
		log.Print(err)
		return 0, false, errors.New("无法创建采集记录")
	}
	r.id = run.ID
	r.cancel = cancel
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer func() {
			cancel()
			r.mu.Lock()
			r.cancel = nil
			r.mu.Unlock()
		}()
		err := r.execute(ctx, &run, detail, req.Pages)
		switch {
		case ctx.Err() != nil:
			run.Status = "stopped"
		case errors.Is(err, browser.ErrManual), errors.Is(err, browser.ErrAgeTimeout), errors.Is(err, browser.ErrAgeRequired):
			run.Status = "manual"
		case err != nil:
			run.Status = "failed"
		case run.Failed > 0:
			run.Status = "partial"
		default:
			run.Status = "completed"
		}
		if err != nil && ctx.Err() == nil {
			run.Errors = append(run.Errors, err.Error())
		}
		end, finish := context.WithTimeout(context.Background(), 5*time.Second)
		defer finish()
		if err := r.DB.Progress(end, run); err != nil {
			log.Printf("写入采集结果失败: %v", err)
		}
	}()
	return r.id, true, nil
}

func (r *Runner) Wait() { r.wg.Wait() }

func (r *Runner) Stop(id int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.id != id || r.cancel == nil {
		return false
	}
	r.cancel()
	return true
}

func (r *Runner) execute(ctx context.Context, run *store.Run, single bool, pages int) error {
	known := func(raw string) (bool, error) {
		found, err := r.DB.HasURL(ctx, "JavDB", raw)
		if err != nil {
			if ctx.Err() == nil {
				log.Print(err)
			}
			return false, errors.New("无法查询资料库")
		}
		if found {
			run.Duplicates++
		}
		return found, nil
	}
	if single {
		if found, err := known(run.Entry); found || err != nil {
			run.Page = 1
			return err
		}
	}
	errProgress := errors.New("无法更新采集进度")
	progress := func() error {
		if err := r.DB.Progress(ctx, *run); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Print(err)
			return errProgress
		}
		return nil
	}
	fetch, closeTab, err := r.Browser.Open(ctx, func(waiting bool) error {
		run.Status = "running"
		if waiting {
			if run.Trigger == "schedule" {
				return browser.ErrAgeRequired
			}
			run.Status = "waiting_age"
		}
		return progress()
	})
	if err != nil {
		return err
	}
	defer closeTab()
	terminal := func(err error) bool {
		return errors.Is(err, browser.ErrManual) || errors.Is(err, browser.ErrDisconnected) ||
			errors.Is(err, browser.ErrAgeTimeout) || errors.Is(err, browser.ErrAgeRequired) || errors.Is(err, errProgress)
	}
	load := func(raw string, detail bool) (*goquery.Document, error) {
		html, final, err := fetch(raw, detail)
		if err != nil && !terminal(err) && ctx.Err() == nil {
			html, final, err = fetch(raw, detail)
		}
		if err != nil {
			return nil, err
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			return nil, errors.New("无法解析网页")
		}
		if _, d, e := Entry(final); e != nil || detail != d {
			return nil, errors.New("页面跳转到非预期地址，请检查登录状态")
		}
		return doc, nil
	}
	seen := map[string]bool{}
	for next := run.Entry; next != "" && run.Page < pages && !seen[next]; {
		run.Page++
		if err := progress(); err != nil {
			return err
		}
		links := []string{next}
		if single {
			next = ""
		} else {
			seen[next] = true
			doc, err := load(next, false)
			if err != nil {
				return err
			}
			links, next, err = parseList(doc, next)
			if err != nil {
				return err
			}
		}
		for _, raw := range links {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if seen[raw] {
				continue
			}
			seen[raw] = true
			if !single {
				found, err := known(raw)
				if err != nil {
					return err
				}
				if found {
					if err := progress(); err != nil {
						return err
					}
					continue
				}
			}
			doc, err := load(raw, true)
			if terminal(err) {
				return err
			}
			var it store.Item
			if err == nil {
				it, err = parseDetail(doc, raw)
			}
			if err == nil {
				var added bool
				added, err = r.DB.Save(ctx, it, run.ID)
				switch {
				case errors.Is(err, store.ErrConflict), errors.Is(err, store.ErrInvalid):
				case err != nil:
					log.Print(err)
					return errors.New("保存资料失败")
				case added:
					run.Added++
				default:
					run.Duplicates++
				}
			}
			if err != nil {
				run.Failed++
				if len(run.Errors) < 10 {
					run.Errors = append(run.Errors, fmt.Sprintf("%s · %s", raw, err))
				}
			}
			if err = progress(); err != nil {
				return err
			}
		}
	}
	return nil
}
