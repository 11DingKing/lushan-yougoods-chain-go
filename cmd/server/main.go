package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/clock"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/config"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/httpapi"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/storage/sqlite"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	store, err := sqlite.Open(rootCtx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer store.Close()
	systemClock := clock.System{}
	deps := service.Dependencies{Store: store, Clock: systemClock}
	auth, err := service.NewAuth(deps, cfg.SessionTTL)
	if err != nil {
		return err
	}
	if _, err := auth.Register(rootCtx, service.RegisterUser{Email: cfg.BootstrapEmail, DisplayName: "Bootstrap Inspector", Password: cfg.BootstrapPassword, Role: domain.RoleInspector}); err != nil && !apperror.IsCode(err, apperror.CodeConflict) {
		return err
	}
	admission, _ := service.NewAdmission(deps)
	grants, _ := service.NewGrants(deps)
	batches, _ := service.NewBatches(deps)
	custody, _ := service.NewCustody(deps)
	sales, _ := service.NewSales(deps)
	quality, _ := service.NewQuality(deps, cfg.WorkerMaxAttempts)
	settlements, _ := service.NewSettlements(deps)
	jobs, _ := service.NewJobs(deps, cfg.WorkerMaxAttempts)
	background, err := worker.New(store, jobs, systemClock, logger, cfg.WorkerPollInterval, cfg.WorkerAttemptTimeout)
	if err != nil {
		return err
	}
	handler := httpapi.New(httpapi.Services{Auth: auth, Admission: admission, Grants: grants, Batches: batches, Custody: custody, Sales: sales, Quality: quality, Settlements: settlements}, store, logger)
	server := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: cfg.WorkerAttemptTimeout, IdleTimeout: cfg.SessionTTL}
	workerDone := make(chan error, 1)
	go func() { workerDone <- background.Run(rootCtx) }()
	serverDone := make(chan error, 1)
	go func() {
		logger.Info("server listening", "address", cfg.Addr, "database", cfg.DatabasePath)
		serverDone <- server.ListenAndServe()
	}()
	select {
	case err := <-serverDone:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case err := <-workerDone:
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
	case <-rootCtx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	select {
	case err := <-workerDone:
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
	default:
	}
	return nil
}
