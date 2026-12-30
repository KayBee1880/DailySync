package kafka

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"dailysync/internal/platform/failure"
)

const (
	maxPollRecords  = 100
	maxAttempts     = 5
	baseBackoff     = time.Second
	maxBackoff      = 30 * time.Second
	fetchRetryDelay = 2 * time.Second
	commitTimeout   = 5 * time.Second
	healthTimeout   = 5 * time.Second
)

type Handler func(ctx context.Context, value []byte) error

type HealthCheck func(ctx context.Context) error

type ConsumerConfig struct {
	Brokers         []string
	ClientID        string
	Group           string
	Topic           string
	DeadLetterTopic string
	Health          HealthCheck
}

type Consumer struct {
	client *kgo.Client
	proc   *processor
}

func NewConsumer(cfg ConsumerConfig) (*Consumer, error) {
	if cfg.Group == "" || cfg.Topic == "" || cfg.DeadLetterTopic == "" {
		return nil, errors.New("kafka: a consumer needs a group, a topic and a dead-letter topic")
	}

	client, err := kgo.NewClient(
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.ClientID(cfg.ClientID),
		kgo.ConsumerGroup(cfg.Group),
		kgo.ConsumeTopics(cfg.Topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.RecordDeliveryTimeout(deliveryTimeout),
	)
	if err != nil {
		return nil, fmt.Errorf("kafka: create consumer: %w", err)
	}

	c := &Consumer{client: client}
	c.proc = &processor{
		group:           cfg.Group,
		deadLetterTopic: cfg.DeadLetterTopic,
		maxAttempts:     maxAttempts,
		health:          cfg.Health,
		backoff:         func(n int) time.Duration { return backoff(n, randomJitter) },
		wait:            sleep,
		produce:         c.produce,
		now:             time.Now,
	}

	return c, nil
}

func (c *Consumer) EnsureTopic(ctx context.Context, topic string, partitions int32) error {
	return EnsureTopic(ctx, c.client, topic, partitions)
}

func (c *Consumer) Close() {
	c.client.CloseAllowingRebalance()
}

func (c *Consumer) Run(ctx context.Context, handle Handler) error {
	for {
		fetches := c.client.PollRecords(ctx, maxPollRecords)
		if ctx.Err() != nil || fetches.IsClientClosed() {
			return nil
		}

		fetchFailed := false
		fetches.EachError(func(topic string, partition int32, err error) {
			log.Printf("kafka consumer: fetch %s/%d: %v", topic, partition, err)
			fetchFailed = true
		})

		records := fetches.Records()
		finished := c.process(ctx, records, handle)
		if finished && len(records) > 0 {
			c.commit(ctx)
		}
		c.client.AllowRebalance()

		if !finished {
			return nil
		}
		if fetchFailed && len(records) == 0 && !sleep(ctx, fetchRetryDelay) {
			return nil
		}
	}
}

func (c *Consumer) process(ctx context.Context, records []*kgo.Record, handle Handler) bool {
	for _, r := range records {
		if !c.proc.handle(ctx, r, handle) {
			return false
		}
	}

	return true
}

func (c *Consumer) produce(ctx context.Context, r *kgo.Record) error {
	return c.client.ProduceSync(ctx, r).FirstErr()
}

func (c *Consumer) commit(ctx context.Context) {
	commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), commitTimeout)
	defer cancel()

	if err := c.client.CommitUncommittedOffsets(commitCtx); err != nil {
		log.Printf("kafka consumer: commit offsets: %v", err)
	}
}

type processor struct {
	group           string
	deadLetterTopic string
	maxAttempts     int
	health          HealthCheck
	backoff         func(n int) time.Duration
	wait            func(ctx context.Context, d time.Duration) bool
	produce         func(ctx context.Context, r *kgo.Record) error
	now             func() time.Time
}

func (p *processor) handle(ctx context.Context, r *kgo.Record, handle Handler) bool {
	attempts, outageWaits := 0, 0
	for {
		err := handle(ctx, r.Value)
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			return false
		}

		if failure.IsPermanent(err) {
			log.Printf("kafka consumer: %s: %v; not retrying", describe(r), err)
			return p.deadLetter(ctx, r, ReasonPermanent, err, attempts+1)
		}

		if healthErr := p.checkHealth(ctx); healthErr != nil {
			if ctx.Err() != nil {
				return false
			}
			d := p.backoff(outageWaits)
			outageWaits++
			log.Printf("kafka consumer: %s: a dependency is unavailable (%v), waiting %s without counting the attempt", describe(r), healthErr, d.Round(time.Millisecond))
			if !p.wait(ctx, d) {
				return false
			}
			continue
		}

		attempts++
		if attempts >= p.maxAttempts {
			log.Printf("kafka consumer: %s: %v; giving up after %d attempts", describe(r), err, attempts)
			return p.deadLetter(ctx, r, ReasonRetriesExhausted, err, attempts)
		}

		d := p.backoff(attempts - 1)
		log.Printf("kafka consumer: %s: %v; attempt %d of %d failed, retrying in %s", describe(r), err, attempts, p.maxAttempts, d.Round(time.Millisecond))
		if !p.wait(ctx, d) {
			return false
		}
	}
}

func (p *processor) checkHealth(ctx context.Context) error {
	if p.health == nil {
		return nil
	}

	healthCtx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()

	return p.health(healthCtx)
}

func (p *processor) deadLetter(ctx context.Context, r *kgo.Record, reason string, cause error, attempts int) bool {
	failedAt := p.now().UTC()
	for tries := 0; ; tries++ {
		err := p.produce(ctx, deadLetterRecord(r, p.deadLetterTopic, p.group, reason, cause, attempts, failedAt))
		if err == nil {
			log.Printf("kafka consumer: %s: sent to %s (%s)", describe(r), p.deadLetterTopic, reason)
			return true
		}
		if ctx.Err() != nil {
			return false
		}

		d := p.backoff(tries)
		log.Printf("kafka consumer: %s: write to %s failed: %v; retrying in %s", describe(r), p.deadLetterTopic, err, d.Round(time.Millisecond))
		if !p.wait(ctx, d) {
			return false
		}
	}
}

func describe(r *kgo.Record) string {
	return fmt.Sprintf("%s/%d offset %d", r.Topic, r.Partition, r.Offset)
}

func backoff(n int, jitter func(limit time.Duration) time.Duration) time.Duration {
	d := baseBackoff
	for i := 0; i < n && d < maxBackoff; i++ {
		d *= 2
	}
	d = min(d, maxBackoff)

	return d + jitter(d/5)
}

func randomJitter(limit time.Duration) time.Duration {
	if limit <= 0 {
		return 0
	}

	return rand.N(limit)
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
