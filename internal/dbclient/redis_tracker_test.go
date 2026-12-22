package dbclient

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

type trackedRedisTestDialer struct {
	t        *testing.T
	handler  func(index int, conn net.Conn) error
	mu       sync.Mutex
	conns    []net.Conn
	dials    int
	errs     []error
	waitDone sync.WaitGroup
}

func newTrackedRedisTestDialer(t *testing.T, handler func(index int, conn net.Conn) error) *trackedRedisTestDialer {
	t.Helper()
	dialer := &trackedRedisTestDialer{t: t, handler: handler}
	t.Cleanup(dialer.close)
	return dialer
}

func (dialer *trackedRedisTestDialer) dial(context.Context, string, string) (net.Conn, error) {
	clientConn, serverConn := net.Pipe()
	dialer.mu.Lock()
	index := dialer.dials
	dialer.dials++
	dialer.conns = append(dialer.conns, clientConn, serverConn)
	dialer.mu.Unlock()
	dialer.waitDone.Add(1)
	go func() {
		defer dialer.waitDone.Done()
		err := dialer.handler(index, serverConn)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) &&
			!errors.Is(err, io.ErrClosedPipe) && !strings.Contains(err.Error(), "closed pipe") {
			dialer.mu.Lock()
			dialer.errs = append(dialer.errs, err)
			dialer.mu.Unlock()
		}
	}()
	return clientConn, nil
}

func (dialer *trackedRedisTestDialer) close() {
	dialer.mu.Lock()
	conns := append([]net.Conn(nil), dialer.conns...)
	dialer.mu.Unlock()
	for _, conn := range conns {
		_ = conn.Close()
	}
	done := make(chan struct{})
	go func() {
		dialer.waitDone.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		dialer.t.Error("Redis test server handlers did not stop")
	}
	dialer.mu.Lock()
	errs := append([]error(nil), dialer.errs...)
	dialer.mu.Unlock()
	for _, err := range errs {
		dialer.t.Errorf("Redis test server handler: %v", err)
	}
}

func serveSlowRedisCommandConn(conn net.Conn, started chan<- struct{}) error {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	for {
		args, err := readRedisCommand(reader)
		if err != nil {
			return err
		}
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			if _, err := io.WriteString(conn, "-ERR unknown command 'hello'\r\n"); err != nil {
				return err
			}
		case "CLIENT", "SELECT":
			if _, err := io.WriteString(conn, "+OK\r\n"); err != nil {
				return err
			}
		case "PING":
			if _, err := io.WriteString(conn, "+PONG\r\n"); err != nil {
				return err
			}
		case "GET":
			if len(args) > 1 && strings.HasPrefix(args[1], "slow") {
				started <- struct{}{}
				_, err := reader.ReadByte()
				return err
			}
			if _, err := io.WriteString(conn, redisBulk("ok")); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected Redis command %#v", args)
		}
	}
}

func serveMonitorRedisConn(conn net.Conn, ready chan<- struct{}, send <-chan string, sent chan<- string) error {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	args, err := readRedisCommand(reader)
	if err != nil {
		return err
	}
	if len(args) == 0 || !strings.EqualFold(args[0], "MONITOR") {
		return fmt.Errorf("unexpected Redis monitor command %#v", args)
	}
	if _, err := io.WriteString(conn, "+OK\r\n"); err != nil {
		return err
	}
	close(ready)
	closed := make(chan error, 1)
	go func() {
		buffer := make([]byte, 1)
		_, err := conn.Read(buffer)
		closed <- err
	}()
	for {
		select {
		case line := <-send:
			if _, err := fmt.Fprintf(conn, "+%s\r\n", line); err != nil {
				return err
			}
			sent <- line
		case err := <-closed:
			return err
		}
	}
}

func serveSubscribeRedisConn(conn net.Conn, ready chan<- struct{}, send <-chan string, sent chan<- string) error {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	for {
		args, err := readRedisCommand(reader)
		if err != nil {
			return err
		}
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			if _, err := io.WriteString(conn, "-ERR unknown command 'hello'\r\n"); err != nil {
				return err
			}
		case "CLIENT":
			if _, err := io.WriteString(conn, "+OK\r\n"); err != nil {
				return err
			}
		case "SUBSCRIBE":
			if len(args) != 2 {
				return fmt.Errorf("unexpected Redis subscribe command %#v", args)
			}
			if _, err := fmt.Fprintf(conn, "*3\r\n$9\r\nsubscribe\r\n$%d\r\n%s\r\n:1\r\n", len(args[1]), args[1]); err != nil {
				return err
			}
			close(ready)
			goto streaming
		default:
			return fmt.Errorf("unexpected Redis command %#v", args)
		}
	}
streaming:
	closed := make(chan error, 1)
	go func() {
		for {
			if _, err := readRedisCommand(reader); err != nil {
				closed <- err
				return
			}
		}
	}()
	for {
		select {
		case line := <-send:
			if _, err := fmt.Fprintf(conn, "*3\r\n$7\r\nmessage\r\n$4\r\nchan\r\n$%d\r\n%s\r\n", len(line), line); err != nil {
				return err
			}
			sent <- line
		case err := <-closed:
			return err
		}
	}
}

func waitRedisDone(t *testing.T, done <-chan error, timeout time.Duration) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		t.Fatal("Redis command did not stop")
		return nil
	}
}

func TestRedisCancelClosesCommandConnectionWithoutBreakingMonitor(t *testing.T) {
	slowStarted := make(chan struct{}, 4)
	monitorReady := make(chan struct{})
	monitorSend := make(chan string, 1)
	monitorSent := make(chan string, 1)
	server := newTrackedRedisTestDialer(t, func(index int, conn net.Conn) error {
		if index == 1 {
			return serveMonitorRedisConn(conn, monitorReady, monitorSend, monitorSent)
		}
		return serveSlowRedisCommandConn(conn, slowStarted)
	})
	client, err := Connect(context.Background(), Config{
		Kind: Redis, Timeout: 15 * time.Second, Dial: server.dial,
	})
	if err != nil {
		t.Fatalf("Connect Redis: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	monitorCtx, stopMonitor := context.WithCancel(context.Background())
	defer stopMonitor()
	monitorLines := make(chan string, 1)
	monitorDone := make(chan error, 1)
	go func() {
		monitorDone <- client.Monitor(monitorCtx, func(line string) bool {
			monitorLines <- line
			return true
		})
	}()
	select {
	case <-monitorReady:
	case <-time.After(2 * time.Second):
		t.Fatal("Monitor connection did not start")
	}

	queryCtx, cancelQuery := context.WithCancel(context.Background())
	queryDone := make(chan error, 1)
	go func() {
		_, err := client.Query(queryCtx, "GET slow-1", 0)
		queryDone <- err
	}()
	select {
	case <-slowStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("slow Redis command did not reach the server")
	}
	cancelQuery()
	if err := waitRedisDone(t, queryDone, 2*time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Query error = %v; want context.Canceled", err)
	}

	wantLine := `1700000000.100000 [0 127.0.0.1:5000] "PING"`
	monitorSend <- wantLine
	select {
	case line := <-monitorLines:
		if line != wantLine {
			t.Fatalf("monitor line = %q; want %q", line, wantLine)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Monitor stream stopped after command cancellation")
	}
	select {
	case err := <-monitorDone:
		t.Fatalf("Monitor exited after command cancellation: %v", err)
	default:
	}

	stopMonitor()
	if err := waitRedisDone(t, monitorDone, 2*time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped Monitor error = %v; want context.Canceled", err)
	}

	queryCtx2, cancelQuery2 := context.WithCancel(context.Background())
	queryDone2 := make(chan error, 1)
	go func() {
		_, err := client.Query(queryCtx2, "GET slow-2", 0)
		queryDone2 <- err
	}()
	select {
	case <-slowStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("second slow Redis command did not reach the server")
	}
	cancelQuery2()
	if err := waitRedisDone(t, queryDone2, 2*time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("second canceled Query error = %v; want context.Canceled", err)
	}
}

func TestRedisCancelClosesCommandConnectionWithoutBreakingSubscribe(t *testing.T) {
	slowStarted := make(chan struct{}, 4)
	subscribeReady := make(chan struct{})
	subscribeSend := make(chan string, 1)
	subscribeSent := make(chan string, 1)
	server := newTrackedRedisTestDialer(t, func(index int, conn net.Conn) error {
		if index == 1 {
			return serveSubscribeRedisConn(conn, subscribeReady, subscribeSend, subscribeSent)
		}
		return serveSlowRedisCommandConn(conn, slowStarted)
	})
	client, err := Connect(context.Background(), Config{
		Kind: Redis, Timeout: 15 * time.Second, Dial: server.dial,
	})
	if err != nil {
		t.Fatalf("Connect Redis: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	subscribeCtx, stopSubscribe := context.WithCancel(context.Background())
	defer stopSubscribe()
	subscribeLines := make(chan string, 1)
	subscribeDone := make(chan error, 1)
	go func() {
		subscribeDone <- client.Subscribe(subscribeCtx, "chan", func(line string) bool {
			subscribeLines <- line
			return true
		})
	}()
	select {
	case <-subscribeReady:
	case <-time.After(2 * time.Second):
		t.Fatal("Subscribe connection did not start")
	}

	queryCtx, cancelQuery := context.WithCancel(context.Background())
	queryDone := make(chan error, 1)
	go func() {
		_, err := client.Query(queryCtx, "GET slow-sub", 0)
		queryDone <- err
	}()
	select {
	case <-slowStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("slow Redis command did not reach the server")
	}
	cancelQuery()
	if err := waitRedisDone(t, queryDone, 2*time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Query error = %v; want context.Canceled", err)
	}

	subscribeSend <- "payload"
	select {
	case line := <-subscribeLines:
		if line != "chan: payload" {
			t.Fatalf("subscribe line = %q; want chan: payload", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Subscribe stream stopped after command cancellation")
	}
	select {
	case err := <-subscribeDone:
		t.Fatalf("Subscribe exited after command cancellation: %v", err)
	default:
	}
	stopSubscribe()
	if err := waitRedisDone(t, subscribeDone, 2*time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped Subscribe error = %v; want context.Canceled", err)
	}
}

func TestRedisConnectionTrackerLeaseOnlyClosesOwnedConnections(t *testing.T) {
	serverConns := make(chan net.Conn, 2)
	tracker := &redisConnectionTracker{dialer: func(context.Context, string, string) (net.Conn, error) {
		clientConn, serverConn := net.Pipe()
		serverConns <- serverConn
		return clientConn, nil
	}}
	t.Cleanup(func() {
		close(serverConns)
		for conn := range serverConns {
			_ = conn.Close()
		}
	})

	first := tracker.beginCommand()
	firstConn, err := tracker.dial(context.Background(), "tcp", "redis.test:6379")
	if err != nil {
		t.Fatal(err)
	}
	first.closeActive()
	first.closeActive()
	if _, err := firstConn.Write([]byte("x")); err == nil {
		t.Fatal("canceled command connection stayed open")
	}
	first.end()

	second := tracker.beginCommand()
	secondConn, err := tracker.dial(context.Background(), "tcp", "redis.test:6379")
	if err != nil {
		t.Fatal(err)
	}
	first.closeActive()
	tracker.mu.Lock()
	registered := len(tracker.conns)
	tracker.mu.Unlock()
	if registered != 1 {
		t.Fatalf("stale command cancel closed new connection: registered=%d", registered)
	}
	second.closeActive()
	second.end()
	if err := secondConn.Close(); err != nil {
		t.Fatalf("second connection close: %v", err)
	}
	tracker.mu.Lock()
	registered = len(tracker.conns)
	tracker.mu.Unlock()
	if registered != 0 {
		t.Fatalf("closed connection remained registered: %d", registered)
	}
}
