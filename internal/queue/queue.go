package queue

import (
	"context"
	"time"

	redis "github.com/redis/go-redis/v9"
)

// Queue is a minimal wrapper around a redis client.
type Queue struct {
	rdb *redis.Client
}

func New(addr string) *Queue {
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	return &Queue{rdb: rdb}
}

func (q *Queue) Close() error {
	return q.rdb.Close()
}

func (q *Queue) Ping(ctx context.Context) error {
	_, err := q.rdb.Ping(ctx).Result()
	return err
}

// CreateConsumerGroup creates a consumer group for a stream (mkstream=true).
func (q *Queue) CreateConsumerGroup(ctx context.Context, stream, group, start string) error {
	// XGroupCreateMkStream creates the group and stream if needed.
	return q.rdb.XGroupCreateMkStream(ctx, stream, group, start).Err()
}

// Add adds an entry to a stream. Returns the entry ID or error.
func (q *Queue) Add(ctx context.Context, stream string, values map[string]interface{}) (string, error) {
	args := &redis.XAddArgs{Stream: stream, Values: values}
	return q.rdb.XAdd(ctx, args).Result()
}

// ReadGroup reads messages for a consumer from a group. If block==0 it will not block.
// Returns messages grouped by stream.
func (q *Queue) ReadGroup(ctx context.Context, group, consumer string, streams []string, count int64, blockMillis int64) ([]redis.XMessage, error) {
	var block time.Duration
	if blockMillis > 0 {
		block = time.Duration(blockMillis) * time.Millisecond
	}
	args := &redis.XReadGroupArgs{Group: group, Consumer: consumer, Streams: streams, Count: count, Block: block}
	res, err := q.rdb.XReadGroup(ctx, args).Result()
	if err != nil {
		return nil, err
	}
	// flatten results: we return messages from the first stream provided
	var out []redis.XMessage
	for _, s := range res {
		out = append(out, s.Messages...)
	}
	return out, nil
}

// Ack acknowledges one or more message IDs on a stream/group.
func (q *Queue) Ack(ctx context.Context, stream, group string, ids ...string) (int64, error) {
	return q.rdb.XAck(ctx, stream, group, ids...).Result()
}

// Pending returns information about pending messages for a stream/group.
func (q *Queue) Pending(ctx context.Context, stream, group string) (*redis.XPending, error) {
	return q.rdb.XPending(ctx, stream, group).Result()
}
