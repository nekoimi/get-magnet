package main

import (
	"context"
	"database/sql"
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
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/pkg/jwt"
	"github.com/nekoimi/get-magnet/internal/profile"
	"github.com/nekoimi/get-magnet/internal/server"
	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
	"github.com/nekoimi/get-magnet/internal/store"
	"github.com/nekoimi/get-magnet/internal/translation"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	check := flag.Bool("check-numbers", false, "report duplicate catalog numbers without applying migrations")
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
	if *check {
		conn, e := sql.Open("postgres", cfg.DSN)
		if e != nil {
			return e
		}
		defer conn.Close()
		return (store.Store{DB: conn}).CheckNumbers()
	}
	jwt.SetSecret(cfg.Secret)
	engine, err := db.Open(cfg.DSN)
	if err != nil {
		return err
	}
	defer engine.Close()
	data := store.Store{DB: engine.DB().DB}
	sources := source.NewRegistry(javdb.Source{})
	seed := model.Task{Name: "JavDB · 有码磁力", Source: "javdb", URL: javdb.Default, Pages: 3, Cron: cfg.LegacyCron}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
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
		return errors.New("已有 get-magnet 实例正在运行")
	}
	if err = data.Init(seed); err != nil {
		return err
	}
	if *legacy {
		return data.Import(ctx, os.Stdout, sources)
	}
	translator, err := translation.Open(ctx, data, cfg.Secret, cfg.LegacyTranslation)
	if err != nil {
		return err
	}
	runner := &collect.Runner{NoImageBrowser: cfg.Manager == "" || cfg.Profile == "", Media: &media.Service{Root: cfg.ImageDir}, Translation: translator, DB: data, Parent: ctx, Sources: sources, Browser: browser.Client{Config: cfg}, Profiles: &profile.Client{}}
	scheduler := collect.NewScheduler(runner)
	if err = runner.Resume(); err != nil {
		return err
	}
	if err = scheduler.Start(); err != nil {
		cancel()
		runner.Wait()
		return err
	}
	srv := http.Server{Addr: ":" + strconv.Itoa(cfg.Port), Handler: server.Router(scheduler, cfg.Manager != "" && cfg.Profile != ""), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	log.Printf("get-magnet 正在监听 %s", srv.Addr)
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	select {
	case err = <-done:
		cancel()
	case <-ctx.Done():
	}
	scheduler.Stop()
	end, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	shutdownErr := srv.Shutdown(end)
	runner.Wait()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return shutdownErr
}
