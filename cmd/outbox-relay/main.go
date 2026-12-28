package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/db"
	"dailysync/internal/platform/kafka"
	"dailysync/internal/platform/outbox"
)

const (
	topicPartitions = 3
	batchSize       = 100
	pollInterval    = time.Second
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	databaseURL := getenv("DATABASE_URL", "postgres://dailysync:dailysync@localhost:5433/dailysync?sslmode=disable")
	brokers := strings.Split(getenv("KAFKA_BROKERS", "localhost:9092"), ",")

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 15*time.Second)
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

	if err := kafka.EnsureTopic(startupCtx, client, lifestyle.EntriesTopic, topicPartitions); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("outbox relay started: brokers %v, polling every %s", brokers, pollInterval)
	err = outbox.NewRelay(pool, kafka.NewPublisher(client), batchSize, pollInterval).Run(ctx)
	log.Println("outbox relay stopped")
	return err
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
