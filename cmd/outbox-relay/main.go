package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/db"
	"dailysync/internal/platform/kafka"
	"dailysync/internal/platform/logging"
	"dailysync/internal/platform/metrics"
	"dailysync/internal/platform/outbox"
)

const (
	batchSize    = 100
	pollInterval = time.Second
)

func main() {
	logging.Setup("outbox-relay")
	if err := run(); err != nil {
		slog.Error("outbox-relay failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	databaseURL := getenv("DATABASE_URL", "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable")
	brokers := strings.Split(getenv("KAFKA_BROKERS", "localhost:9092"), ",")
	metricsAddr := getenv("METRICS_ADDR", ":9101")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startupCtx, cancelStartup := context.WithTimeout(ctx, 15*time.Second)
	defer cancelStartup()

	pool, err := db.NewPool(startupCtx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	client, err := kafka.NewClient(brokers, "dailysync-outbox-relay")
	if err != nil {
		return err
	}
	defer client.Close()

	if err := kafka.EnsureTopic(startupCtx, client, lifestyle.EntriesTopic, lifestyle.EntriesTopicPartitions); err != nil {
		return err
	}

	reg := metrics.NewRegistry()
	reg.MustRegister(metrics.NewPoolCollector(pool))
	relay := outbox.NewRelay(pool, kafka.NewPublisher(client), batchSize, pollInterval, outbox.NewRelayMetrics(reg))

	if err := metrics.Start(ctx, metricsAddr, reg); err != nil {
		return err
	}

	slog.Info("outbox relay started", "brokers", brokers, "poll_interval", pollInterval.String())
	err = relay.Run(ctx)
	slog.Info("outbox-relay stopped")
	return err
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
