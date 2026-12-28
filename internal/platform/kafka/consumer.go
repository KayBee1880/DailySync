package kafka

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	maxPollRecords = 100
	retryDelay     = 2 * time.Second
	commitTimeout  = 5 * time.Second
)

type Handler func(ctx context.Context, value []byte) error

type Consumer struct {
	client     *kgo.Client
	retryDelay time.Duration
}

func NewConsumer(brokers []string, clientID, group, topic string) (*Consumer, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ClientID(clientID),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
	)
	if err != nil {
		return nil, fmt.Errorf("kafka: create consumer: %w", err)
	}

	return &Consumer{client: client, retryDelay: retryDelay}, nil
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
		if fetchFailed && len(records) == 0 && !sleep(ctx, c.retryDelay) {
			return nil
		}
	}
}

func (c *Consumer) process(ctx context.Context, records []*kgo.Record, handle Handler) bool {
	for _, r := range records {
		ok := retry(ctx, c.retryDelay, func(ctx context.Context) error {
			return handle(ctx, r.Value)
		}, func(err error) {
			log.Printf("kafka consumer: %s/%d offset %d: %v; retrying in %s", r.Topic, r.Partition, r.Offset, err, c.retryDelay)
		})
		if !ok {
			return false
		}
	}

	return true
}

func (c *Consumer) commit(ctx context.Context) {
	commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), commitTimeout)
	defer cancel()

	if err := c.client.CommitUncommittedOffsets(commitCtx); err != nil {
		log.Printf("kafka consumer: commit offsets: %v", err)
	}
}

func retry(ctx context.Context, delay time.Duration, fn func(context.Context) error, onError func(error)) bool {
	for {
		err := fn(ctx)
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			return false
		}

		onError(err)
		if !sleep(ctx, delay) {
			return false
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
