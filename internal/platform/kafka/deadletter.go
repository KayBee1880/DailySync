package kafka

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	DeadLetterPartitions int32 = 1

	ReasonPermanent        = "permanent"
	ReasonRetriesExhausted = "retries_exhausted"

	HeaderSourceTopic     = "dlq.source_topic"
	HeaderSourcePartition = "dlq.source_partition"
	HeaderSourceOffset    = "dlq.source_offset"
	HeaderConsumerGroup   = "dlq.consumer_group"
	HeaderReason          = "dlq.reason"
	HeaderError           = "dlq.error"
	HeaderAttempts        = "dlq.attempts"
	HeaderFailedAt        = "dlq.failed_at"

	deadLetterHeaderPrefix = "dlq."
	deadLetterPartition    = 0
)

func deadLetterRecord(r *kgo.Record, topic, group, reason string, cause error, attempts int, failedAt time.Time) *kgo.Record {
	headers := originalHeaders(r)
	headers = append(headers,
		kgo.RecordHeader{Key: HeaderSourceTopic, Value: []byte(r.Topic)},
		kgo.RecordHeader{Key: HeaderSourcePartition, Value: []byte(strconv.Itoa(int(r.Partition)))},
		kgo.RecordHeader{Key: HeaderSourceOffset, Value: []byte(strconv.FormatInt(r.Offset, 10))},
		kgo.RecordHeader{Key: HeaderConsumerGroup, Value: []byte(group)},
		kgo.RecordHeader{Key: HeaderReason, Value: []byte(reason)},
		kgo.RecordHeader{Key: HeaderError, Value: []byte(cause.Error())},
		kgo.RecordHeader{Key: HeaderAttempts, Value: []byte(strconv.Itoa(attempts))},
		kgo.RecordHeader{Key: HeaderFailedAt, Value: []byte(failedAt.Format(time.RFC3339Nano))},
	)

	return &kgo.Record{Topic: topic, Key: r.Key, Value: r.Value, Headers: headers}
}

func ReplayRecord(deadLetter *kgo.Record) (*kgo.Record, error) {
	topic := Header(deadLetter, HeaderSourceTopic)
	if topic == "" {
		return nil, fmt.Errorf("kafka: dead letter at offset %d has no %s header", deadLetter.Offset, HeaderSourceTopic)
	}

	return &kgo.Record{Topic: topic, Key: deadLetter.Key, Value: deadLetter.Value, Headers: originalHeaders(deadLetter)}, nil
}

func Header(r *kgo.Record, key string) string {
	for _, h := range r.Headers {
		if h.Key == key {
			return string(h.Value)
		}
	}

	return ""
}

func originalHeaders(r *kgo.Record) []kgo.RecordHeader {
	headers := make([]kgo.RecordHeader, 0, len(r.Headers)+8)
	for _, h := range r.Headers {
		if !strings.HasPrefix(h.Key, deadLetterHeaderPrefix) {
			headers = append(headers, h)
		}
	}

	return headers
}

type DeadLetterQueue struct {
	client      *kgo.Client
	admin       *kadm.Client
	topic       string
	replayGroup string
}

type DeadLetterStatus struct {
	Start    int64
	End      int64
	Replayed int64
}

func NewDeadLetterQueue(brokers []string, clientID, topic, replayGroup string) (*DeadLetterQueue, error) {
	client, err := NewClient(brokers, clientID)
	if err != nil {
		return nil, err
	}

	return &DeadLetterQueue{client: client, admin: kadm.NewClient(client), topic: topic, replayGroup: replayGroup}, nil
}

func (q *DeadLetterQueue) Close() {
	q.client.Close()
}

func (q *DeadLetterQueue) Status(ctx context.Context) (DeadLetterStatus, error) {
	start, err := q.listedOffset(ctx, q.admin.ListStartOffsets)
	if err != nil {
		return DeadLetterStatus{}, err
	}
	end, err := q.listedOffset(ctx, q.admin.ListEndOffsets)
	if err != nil {
		return DeadLetterStatus{}, err
	}

	replayed := start
	committed, err := q.admin.FetchOffsets(ctx, q.replayGroup)
	if err != nil && !errors.Is(err, kerr.GroupIDNotFound) {
		return DeadLetterStatus{}, fmt.Errorf("kafka: fetch offsets of %s: %w", q.replayGroup, err)
	}
	if o, ok := committed.Lookup(q.topic, deadLetterPartition); ok && o.Err == nil && o.At > replayed {
		replayed = min(o.At, end)
	}

	return DeadLetterStatus{Start: start, End: end, Replayed: replayed}, nil
}

func (q *DeadLetterQueue) listedOffset(ctx context.Context, list func(context.Context, ...string) (kadm.ListedOffsets, error)) (int64, error) {
	offsets, err := list(ctx, q.topic)
	if err != nil {
		return 0, fmt.Errorf("kafka: list offsets of %s: %w", q.topic, err)
	}

	o, ok := offsets.Lookup(q.topic, deadLetterPartition)
	if !ok || errors.Is(o.Err, kerr.UnknownTopicOrPartition) {
		return 0, fmt.Errorf("kafka: topic %s does not exist yet; it is created when its worker starts", q.topic)
	}
	if o.Err != nil {
		return 0, fmt.Errorf("kafka: list offsets of %s: %w", q.topic, o.Err)
	}

	return o.Offset, nil
}

func (q *DeadLetterQueue) Read(ctx context.Context, from, end int64, fn func(*kgo.Record) error) error {
	if from >= end {
		return nil
	}

	q.client.AddConsumePartitions(map[string]map[int32]kgo.Offset{
		q.topic: {deadLetterPartition: kgo.NewOffset().At(from)},
	})
	defer q.client.RemoveConsumePartitions(map[string][]int32{q.topic: {deadLetterPartition}})

	for {
		fetches := q.client.PollFetches(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		var fetchErr error
		fetches.EachError(func(topic string, partition int32, err error) {
			fetchErr = fmt.Errorf("kafka: fetch %s/%d: %w", topic, partition, err)
		})
		if fetchErr != nil {
			return fetchErr
		}

		for _, r := range fetches.Records() {
			if r.Offset >= end {
				return nil
			}
			if err := fn(r); err != nil {
				return err
			}
			if r.Offset+1 >= end {
				return nil
			}
		}
	}
}

func (q *DeadLetterQueue) Republish(ctx context.Context, deadLetter *kgo.Record) (*kgo.Record, error) {
	r, err := ReplayRecord(deadLetter)
	if err != nil {
		return nil, err
	}

	if err := q.client.ProduceSync(ctx, r).FirstErr(); err != nil {
		return nil, fmt.Errorf("kafka: republish dead letter at offset %d: %w", deadLetter.Offset, err)
	}

	return r, nil
}

func (q *DeadLetterQueue) MarkReplayed(ctx context.Context, next int64) error {
	offsets := make(kadm.Offsets)
	offsets.AddOffset(q.topic, deadLetterPartition, next, -1)

	if err := q.admin.CommitAllOffsets(ctx, q.replayGroup, offsets); err != nil {
		return fmt.Errorf("kafka: record replay progress in %s: %w", q.replayGroup, err)
	}

	return nil
}
