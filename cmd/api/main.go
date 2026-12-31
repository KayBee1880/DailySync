package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dailysync/internal/analytics"
	"dailysync/internal/auth"
	"dailysync/internal/dashboard"
	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
	"dailysync/internal/notifications"
	"dailysync/internal/platform/db"
	"dailysync/internal/platform/httpserver"
	"dailysync/internal/platform/logging"
	"dailysync/internal/platform/metrics"
	"dailysync/internal/platform/outbox"
)

func main() {
	logging.Setup("api")
	if err := run(); err != nil {
		slog.Error("api failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	port := getenv("PORT", "8080")
	databaseURL := getenv("DATABASE_URL", "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable")
	metricsAddr := getenv("METRICS_ADDR", ":9100")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startupCtx, cancelStartup := context.WithTimeout(ctx, 10*time.Second)
	defer cancelStartup()

	pool, err := db.NewPool(startupCtx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	reg := metrics.NewRegistry()
	reg.MustRegister(metrics.NewPoolCollector(pool), outbox.NewBacklogCollector(pool))

	authService, err := auth.NewService(pool)
	if err != nil {
		return err
	}

	lifestyleService := lifestyle.NewService(pool)
	goalsService := goals.NewService(pool, lifestyleService)
	analyticsService := analytics.NewService(pool, lifestyleService)
	notificationsService := notifications.NewService(pool)
	dashboardService := dashboard.NewService(lifestyleService, goalsService, analyticsService, notificationsService)

	server := &http.Server{
		Addr: ":" + port,
		Handler: httpserver.NewRouter(pool, httpserver.Handlers{
			Auth:          auth.NewHandler(authService),
			Lifestyle:     lifestyle.NewHandler(lifestyleService),
			Goals:         goals.NewHandler(goalsService),
			Analytics:     analytics.NewHandler(analyticsService),
			Notifications: notifications.NewHandler(notificationsService),
			Dashboard:     dashboard.NewHandler(dashboardService),
		}, httpserver.NewMetrics(reg)),
	}

	if err := metrics.Start(ctx, metricsAddr, reg); err != nil {
		return err
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("dailysync api listening", "addr", ":"+port)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelShutdown()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}

	return nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
