package queue
package queue

import (
    "context"

    redis "github.com/redis/go-redis/v9"
)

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
