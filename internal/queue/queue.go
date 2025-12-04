package queue

import (
	"context"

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
