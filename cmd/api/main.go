package main

import (
	"context"
	"log"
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
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	port := getenv("PORT", "8080")
	databaseURL := getenv("DATABASE_URL", "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable")

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStartup()

	pool, err := db.NewPool(startupCtx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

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
		}),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		log.Printf("dailysync api listening on :%s", port)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
	case <-ctx.Done():
		log.Println("shutting down...")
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
