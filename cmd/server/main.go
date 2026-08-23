package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/bootstrap"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/config"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/httpapi"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("config", "error", err)
		os.Exit(1)
	}
	db, err := storage.Open(cfg.DatabasePath)
	if err != nil {
		logger.Error("database", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := storage.Migrate(context.Background(), db); err != nil {
		logger.Error("migration", "error", err)
		os.Exit(1)
	}
	if err := bootstrap.Apply(context.Background(), db, bootstrap.Config{
		OrganizationName: os.Getenv("YANGQUAN_BOOTSTRAP_ORG"),
		OperatorEmail:    os.Getenv("YANGQUAN_BOOTSTRAP_OPERATOR_EMAIL"), OperatorPassword: os.Getenv("YANGQUAN_BOOTSTRAP_OPERATOR_PASSWORD"),
		AnalystEmail: os.Getenv("YANGQUAN_BOOTSTRAP_ANALYST_EMAIL"), AnalystPassword: os.Getenv("YANGQUAN_BOOTSTRAP_ANALYST_PASSWORD"),
	}); err != nil {
		logger.Error("bootstrap", "error", err)
		os.Exit(1)
	}
	app := httpapi.New(db, cfg, logger)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	w := worker.New(db, logger)
	go w.Run(ctx)
	srv := &http.Server{Addr: cfg.Address, Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		logger.Info("server_started", "addr", cfg.Address)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
	w.Stop()
}
