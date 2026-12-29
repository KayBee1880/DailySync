package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
	"dailysync/internal/notifications"
	"dailysync/internal/platform/db"
	"dailysync/internal/platform/kafka"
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

	consumer, err := kafka.NewConsumer(kafka.ConsumerConfig{
		Brokers:         brokers,
		ClientID:        "dailysync-notification-worker",
		Group:           notifications.ConsumerGroup,
		Topic:           lifestyle.EntriesTopic,
		DeadLetterTopic: notifications.DeadLetterTopic,
		Health:          pool.Ping,
	})
	if err != nil {
		return err
	}
	defer consumer.Close()

	if err := consumer.EnsureTopic(startupCtx, lifestyle.EntriesTopic, lifestyle.EntriesTopicPartitions); err != nil {
		return err
	}
	if err := consumer.EnsureTopic(startupCtx, notifications.DeadLetterTopic, kafka.DeadLetterPartitions); err != nil {
		return err
	}

	lifestyleService := lifestyle.NewService(pool)
	projector := notifications.NewProjector(pool, goals.NewService(pool, lifestyleService), lifestyleService)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("notification worker started: group %s, topic %s, dead letters %s, brokers %v", notifications.ConsumerGroup, lifestyle.EntriesTopic, notifications.DeadLetterTopic, brokers)
	err = consumer.Run(ctx, projector.Handle)
	log.Println("notification worker stopped")
	return err
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
