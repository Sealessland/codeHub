package redisscheduler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"genie-edgecloud-platform/internal/config"

	"github.com/redis/go-redis/v9"
)

var releaseLockScript = redis.NewScript(`
if redis.call("get", KEYS[1]) == ARGV[1] then
  return redis.call("del", KEYS[1])
end
return 0
`)

type State struct {
	client *redis.Client
	prefix string
}

func NewState(ctx context.Context, cfg config.Config) (*State, error) {
	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		opts = &redis.Options{Addr: cfg.RedisURL}
	}
	client := redis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return &State{
		client: client,
		prefix: cfg.RedisKeyPrefix,
	}, nil
}

func (s *State) Close() error {
	return s.client.Close()
}

func (s *State) AcquireScheduleLock(ctx context.Context, taskID string, ttl time.Duration) (string, bool, error) {
	token := randomToken()
	ok, err := s.client.SetNX(ctx, s.scheduleLockKey(taskID), token, ttl).Result()
	return token, ok, err
}

func (s *State) ReleaseScheduleLock(ctx context.Context, taskID, token string) error {
	return releaseLockScript.Run(ctx, s.client, []string{s.scheduleLockKey(taskID)}, token).Err()
}

func (s *State) AcquireNodeLock(ctx context.Context, nodeID string, ttl time.Duration) (string, bool, error) {
	token := randomToken()
	ok, err := s.client.SetNX(ctx, s.nodeLockKey(nodeID), token, ttl).Result()
	return token, ok, err
}

func (s *State) ReleaseNodeLock(ctx context.Context, nodeID, token string) error {
	return releaseLockScript.Run(ctx, s.client, []string{s.nodeLockKey(nodeID)}, token).Err()
}

func (s *State) AcquireRetryPollerLock(ctx context.Context, ttl time.Duration) (string, bool, error) {
	token := randomToken()
	ok, err := s.client.SetNX(ctx, s.retryPollerLockKey(), token, ttl).Result()
	return token, ok, err
}

func (s *State) ReleaseRetryPollerLock(ctx context.Context, token string) error {
	return releaseLockScript.Run(ctx, s.client, []string{s.retryPollerLockKey()}, token).Err()
}

func (s *State) IncrementRetry(ctx context.Context, taskID string) (int, error) {
	key := s.retryCountKey(taskID)
	pipe := s.client.TxPipeline()
	countCmd := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, 24*time.Hour)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return int(countCmd.Val()), nil
}

func (s *State) ClearRetryState(ctx context.Context, taskID string) error {
	pipe := s.client.TxPipeline()
	pipe.Del(ctx, s.retryCountKey(taskID))
	pipe.ZRem(ctx, s.retryQueueKey(), taskID)
	_, err := pipe.Exec(ctx)
	return err
}

func (s *State) ScheduleRetry(ctx context.Context, taskID string, availableAt time.Time) error {
	return s.client.ZAdd(ctx, s.retryQueueKey(), redis.Z{
		Score:  float64(availableAt.UnixMilli()),
		Member: taskID,
	}).Err()
}

func (s *State) ListReadyRetries(ctx context.Context, limit int, until time.Time) ([]string, error) {
	return s.client.ZRangeByScore(ctx, s.retryQueueKey(), &redis.ZRangeBy{
		Min:    "-inf",
		Max:    strconv.FormatInt(until.UnixMilli(), 10),
		Offset: 0,
		Count:  int64(limit),
	}).Result()
}

func (s *State) RemoveRetry(ctx context.Context, taskID string) error {
	return s.client.ZRem(ctx, s.retryQueueKey(), taskID).Err()
}

func (s *State) retryQueueKey() string {
	return s.prefix + ":scheduler:retry"
}

func (s *State) retryCountKey(taskID string) string {
	return s.prefix + ":scheduler:retry_count:" + taskID
}

func (s *State) scheduleLockKey(taskID string) string {
	return s.prefix + ":scheduler:lock:" + taskID
}

func (s *State) nodeLockKey(nodeID string) string {
	return s.prefix + ":scheduler:node_lock:" + nodeID
}

func (s *State) retryPollerLockKey() string {
	return s.prefix + ":scheduler:retry_poller_lock"
}

func randomToken() string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
