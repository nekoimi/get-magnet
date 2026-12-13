package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/config"
	"github.com/nekoimi/get-magnet/internal/db"
	"github.com/nekoimi/get-magnet/internal/pkg/jwt"
	"github.com/nekoimi/get-magnet/internal/server"
	"github.com/nekoimi/get-magnet/internal/store"
	"github.com/robfig/cron/v3"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	legacy := flag.Bool("import-legacy", false, "import magnets without starting the server")
	flag.Parse()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return err
	}
	time.Local = loc
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	jwt.SetSecret(cfg.Secret)
	engine, err := db.Open(cfg.DSN)
	if err != nil {
		return err
	}
	defer engine.Close()
	data := store.Store{DB: engine.DB().DB}
	if err = data.Init(); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *legacy {
		return data.Import(ctx, os.Stdout)
	}
	// Only the active instance may mark abandoned runs and launch new ones.
	conn, err := data.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked bool
	if err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(72840501)").Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errors.New("已有 Scrapio 实例正在运行")
	}
	if _, err = data.Exec("UPDATE collection_runs SET status='interrupted',finished_at=now() WHERE status IN ('running','waiting_age')"); err != nil {
		return err
	}
	runner := &collect.Runner{DB: data, Parent: ctx, Browser: browser.Client{Config: cfg}}
	scheduler := cron.New(cron.WithLocation(loc))
	if cfg.Cron != "" {
		_, err = scheduler.AddFunc(cfg.Cron, func() {
			if _, _, err := runner.Start(collect.Request{}, "schedule"); err != nil {
				log.Print(err)
			}
		})
		if err != nil {
			return err
		}
		scheduler.Start()
	}
	srv := http.Server{Addr: ":" + strconv.Itoa(cfg.Port), Handler: server.Router(runner, cfg.Manager != "" && cfg.Profile != ""), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	log.Printf("Scrapio 正在监听 %s", srv.Addr)
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	select {
	case err = <-done:
		cancel()
	case <-ctx.Done():
	}
	<-scheduler.Stop().Done()
	end, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	shutdownErr := srv.Shutdown(end)
	runner.Wait()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return shutdownErr
}
