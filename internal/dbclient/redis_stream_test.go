package dbclient

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func redisStreamFixture(t *testing.T) (*Client, net.Conn) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() { _ = serverConn.Close() })
	client := &Client{kind: Redis, redisOptions: &redis.Options{
		Addr: "redis.test:6379",
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
	}}
	return client, serverConn
}

func readRedisMonitorCommand(t *testing.T, reader *bufio.Reader, args int) {
	t.Helper()
	for index := 0; index < 1+args*2; index++ {
		if _, err := reader.ReadString('\n'); err != nil {
			t.Errorf("read Redis command: %v", err)
			return
		}
	}
}

func TestRedisMonitorStreamsLinesAndStops(t *testing.T) {
	client, serverConn := redisStreamFixture(t)
	lines := make(chan string, 1)
	go func() {
		reader := bufio.NewReader(serverConn)
		readRedisMonitorCommand(t, reader, 1)
		_, _ = serverConn.Write([]byte("+OK\r\n"))
		_, _ = serverConn.Write([]byte("+1700000000.123456 [0 127.0.0.1:5000] \"PING\"\r\n"))
		_, _ = reader.ReadString('\n')
	}()
	err := client.Monitor(context.Background(), func(line string) bool {
		lines <- line
		return false
	})
	if err != nil {
		t.Fatalf("Monitor error = %v", err)
	}
	select {
	case line := <-lines:
		if line != `1700000000.123456 [0 127.0.0.1:5000] "PING"` {
			t.Fatalf("monitor line = %q", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Monitor did not deliver a line")
	}
}

func TestRedisMonitorStopsWhenContextIsCanceled(t *testing.T) {
	client, serverConn := redisStreamFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	go func() {
		reader := bufio.NewReader(serverConn)
		readRedisMonitorCommand(t, reader, 1)
		_, _ = serverConn.Write([]byte("+OK\r\n"))
		close(started)
		_, _ = reader.ReadString('\n')
	}()
	done := make(chan error, 1)
	go func() { done <- client.Monitor(ctx, func(string) bool { return true }) }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("Monitor did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Monitor error = %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Monitor did not stop after cancel")
	}
}

func TestRedisMonitorRequiresAnOpenClient(t *testing.T) {
	var client *Client
	if err := client.Monitor(context.Background(), func(string) bool { return true }); !errors.Is(err, errClientClosed) {
		t.Fatalf("nil Monitor error = %v, want errClientClosed", err)
	}
}

func TestRedisSubscribeRejectsEmptyChannel(t *testing.T) {
	client := &Client{kind: Redis, redis: redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})}
	if err := client.Subscribe(context.Background(), "  ", func(string) bool { return true }); err == nil || !strings.Contains(err.Error(), "channel") {
		t.Fatalf("empty channel error = %v", err)
	}
}
