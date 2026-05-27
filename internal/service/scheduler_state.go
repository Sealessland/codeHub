package service

import (
	"context"
	"time"
)

type SchedulerState interface {
	AcquireScheduleLock(context.Context, string, time.Duration) (string, bool, error)
	ReleaseScheduleLock(context.Context, string, string) error
	AcquireNodeLock(context.Context, string, time.Duration) (string, bool, error)
	ReleaseNodeLock(context.Context, string, string) error
	AcquireRetryPollerLock(context.Context, time.Duration) (string, bool, error)
	ReleaseRetryPollerLock(context.Context, string) error
	IncrementRetry(context.Context, string) (int, error)
	ClearRetryState(context.Context, string) error
	ScheduleRetry(context.Context, string, time.Time) error
	ListReadyRetries(context.Context, int, time.Time) ([]string, error)
	RemoveRetry(context.Context, string) error
}
