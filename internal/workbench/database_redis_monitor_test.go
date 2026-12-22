package workbench

import (
	"context"
	"testing"
	"time"

	"motty/internal/dbclient"
)

// streamDatabaseClient satisfies databaseClient plus the redisStreamClient
// streaming capability; the stream blocks until its context is cancelled.
type streamDatabaseClient struct {
	sessionDatabaseClient
}

func (client *streamDatabaseClient) Monitor(ctx context.Context, _ func(string) bool) error {
	<-ctx.Done()
	return ctx.Err()
}

func (client *streamDatabaseClient) Subscribe(ctx context.Context, _ string, _ func(string) bool) error {
	<-ctx.Done()
	return ctx.Err()
}

// drainMonitorPosts runs every posted callback, returning after a quiet
// period so asynchronously queued stream exits are all executed.
func drainMonitorPosts(posted <-chan func()) {
	for {
		select {
		case run := <-posted:
			run()
		case <-time.After(100 * time.Millisecond):
			return
		}
	}
}

func TestDatabaseRedisMonitorRestartKeepsNewStreamState(t *testing.T) {
	client := &streamDatabaseClient{sessionDatabaseClient{kind: dbclient.Redis}}
	w, posted := sessionFixture(t, dbclient.Redis, client)

	w.startRedisMonitor()
	if !w.redisMonitor.running || w.redisMonitor.cancel == nil {
		t.Fatal("first start did not mark the stream running with a cancel")
	}
	w.stopRedisMonitor()
	if w.redisMonitor.running || w.redisMonitor.cancel != nil {
		t.Fatal("stop left the stream running or kept a cancel")
	}

	// 立即重启后再执行旧流的退出回调：序号不一致时不得清掉新流的运行态。
	w.startRedisMonitor()
	if !w.redisMonitor.running {
		t.Fatal("restart did not mark the new stream running")
	}
	drainMonitorPosts(posted)
	if !w.redisMonitor.running || w.redisMonitor.cancel == nil {
		t.Fatal("old stream exit reset the new stream state")
	}
	if w.redisMonitor.error != "" {
		t.Fatalf("old stream exit wrote an error: %q", w.redisMonitor.error)
	}

	w.stopRedisMonitor()
	drainMonitorPosts(posted)
	if w.redisMonitor.running || w.redisMonitor.cancel != nil {
		t.Fatal("stop after restart left the stream running or kept a cancel")
	}
}
