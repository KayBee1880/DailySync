package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"dailysync/internal/analytics"
	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/db"
	"dailysync/internal/platform/kafka"
	"dailysync/internal/platform/logging"
	"dailysync/internal/platform/metrics"
)

func main() {
	logging.Setup("analytics-worker")
	if err := run(); err != nil {
		slog.Error("analytics-worker failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	databaseURL := getenv("DATABASE_URL", "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable")
	brokers := strings.Split(getenv("KAFKA_BROKERS", "localhost:9092"), ",")
	metricsAddr := getenv("METRICS_ADDR", ":9102")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startupCtx, cancelStartup := context.WithTimeout(ctx, 15*time.Second)
	defer cancelStartup()

	pool, err := db.NewPool(startupCtx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	reg := metrics.NewRegistry()
	reg.MustRegister(metrics.NewPoolCollector(pool))

	consumer, err := kafka.NewConsumer(kafka.ConsumerConfig{
		Brokers:         brokers,
		ClientID:        "dailysync-analytics-worker",
		Group:           analytics.ConsumerGroup,
		Topic:           lifestyle.EntriesTopic,
		DeadLetterTopic: analytics.DeadLetterTopic,
		Health:          pool.Ping,
		Metrics:         kafka.NewConsumerMetrics(reg),
	})
	if err != nil {
		return err
	}
	defer consumer.Close()

	if err := consumer.EnsureTopic(startupCtx, lifestyle.EntriesTopic, lifestyle.EntriesTopicPartitions); err != nil {
		return err
	}
	if err := consumer.EnsureTopic(startupCtx, analytics.DeadLetterTopic, kafka.DeadLetterPartitions); err != nil {
		return err
	}

	projector := analytics.NewProjector(pool, metrics.NewEventMetrics(reg, "analytics"))

	if err := metrics.Start(ctx, metricsAddr, reg); err != nil {
		return err
	}

	slog.Info("analytics worker started",
		"group", analytics.ConsumerGroup, "topic", lifestyle.EntriesTopic, "dead_letter_topic", analytics.DeadLetterTopic, "brokers", brokers)
	err = consumer.Run(ctx, projector.Handle)
	slog.Info("analytics-worker stopped")
	return err
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
