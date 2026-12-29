package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"dailysync/internal/analytics"
	"dailysync/internal/notifications"
	"dailysync/internal/platform/kafka"
)

const (
	replayGroupPrefix = "dailysync-dlq-replay-"
	timeout           = time.Minute
	usage             = "usage: dlq list|replay -consumer analytics|notifications"
)

var deadLetterTopics = map[string]string{
	"analytics":     analytics.DeadLetterTopic,
	"notifications": notifications.DeadLetterTopic,
}

type command struct {
	name     string
	consumer string
	topic    string
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "dlq:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	cmd, err := parseArgs(args)
	if err != nil {
		return err
	}

	brokers := strings.Split(getenv("KAFKA_BROKERS", "localhost:9092"), ",")
	q, err := kafka.NewDeadLetterQueue(brokers, "dailysync-dlq", cmd.topic, replayGroupPrefix+cmd.consumer)
	if err != nil {
		return err
	}
	defer q.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	status, err := q.Status(ctx)
	if err != nil {
		return err
	}

	if cmd.name == "list" {
		return list(ctx, q, cmd.topic, status, out)
	}
	return replay(ctx, q, cmd.topic, status, out)
}

func parseArgs(args []string) (command, error) {
	if len(args) == 0 || (args[0] != "list" && args[0] != "replay") {
		return command{}, errors.New(usage)
	}

	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	consumer := flags.String("consumer", "", "analytics or notifications")
	if err := flags.Parse(args[1:]); err != nil {
		return command{}, fmt.Errorf("%v\n%s", err, usage)
	}

	topic, ok := deadLetterTopics[*consumer]
	if !ok {
		names := make([]string, 0, len(deadLetterTopics))
		for name := range deadLetterTopics {
			names = append(names, name)
		}
		slices.Sort(names)
		return command{}, fmt.Errorf("-consumer must be one of: %s\n%s", strings.Join(names, ", "), usage)
	}

	return command{name: args[0], consumer: *consumer, topic: topic}, nil
}

func list(ctx context.Context, q *kafka.DeadLetterQueue, topic string, status kafka.DeadLetterStatus, out io.Writer) error {
	fmt.Fprintf(out, "%s: %d dead letter(s), %d replayed\n", topic, status.End-status.Start, status.Replayed-status.Start)

	return q.Read(ctx, status.Start, status.End, func(r *kgo.Record) error {
		fmt.Fprint(out, "\n"+describe(r, r.Offset < status.Replayed))
		return nil
	})
}

func replay(ctx context.Context, q *kafka.DeadLetterQueue, topic string, status kafka.DeadLetterStatus, out io.Writer) error {
	if status.Replayed >= status.End {
		fmt.Fprintf(out, "%s: nothing to replay\n", topic)
		return nil
	}

	replayed := 0
	err := q.Read(ctx, status.Replayed, status.End, func(r *kgo.Record) error {
		sent, err := q.Republish(ctx, r)
		if err != nil {
			return err
		}
		if err := q.MarkReplayed(ctx, r.Offset+1); err != nil {
			return err
		}

		replayed++
		fmt.Fprintf(out, "replayed #%d %s to %s\n", r.Offset, eventLabel(r), sent.Topic)
		return nil
	})

	fmt.Fprintf(out, "%s: replayed %d dead letter(s)\n", topic, replayed)
	return err
}

func describe(r *kgo.Record, replayed bool) string {
	state := "pending"
	if replayed {
		state = "replayed"
	}

	return fmt.Sprintf("#%d  %s  %s  %s after %s attempt(s)\n    %s  from %s/%s offset %s\n    %s\n",
		r.Offset, state, kafka.Header(r, kafka.HeaderFailedAt), kafka.Header(r, kafka.HeaderReason), kafka.Header(r, kafka.HeaderAttempts),
		eventLabel(r), kafka.Header(r, kafka.HeaderSourceTopic), kafka.Header(r, kafka.HeaderSourcePartition), kafka.Header(r, kafka.HeaderSourceOffset),
		kafka.Header(r, kafka.HeaderError),
	)
}

func eventLabel(r *kgo.Record) string {
	eventType, eventID := kafka.Header(r, "event_type"), kafka.Header(r, "event_id")
	if eventType == "" && eventID == "" {
		return "(no event headers)"
	}

	return strings.TrimSpace(eventType + " " + eventID)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
