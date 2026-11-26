package dbclient

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestNormalizeConfig(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   Config
		address string
		timeout time.Duration
	}{
		{name: "mysql defaults", input: Config{Kind: MySQL}, address: "127.0.0.1:3306", timeout: 15 * time.Second},
		{name: "redis defaults", input: Config{Kind: Redis}, address: "127.0.0.1:6379", timeout: 15 * time.Second},
		{name: "explicit values", input: Config{Kind: MySQL, Address: " db.example:3307 ", Timeout: 3 * time.Second}, address: "db.example:3307", timeout: 3 * time.Second},
		{name: "negative timeout", input: Config{Kind: Redis, Timeout: -time.Second}, address: "127.0.0.1:6379", timeout: 15 * time.Second},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got := normalizeConfig(test.input)
			if got.Address != test.address || got.Timeout != test.timeout {
				t.Fatalf("normalizeConfig() address=%q timeout=%s; want %q %s", got.Address, got.Timeout, test.address, test.timeout)
			}
		})
	}
}

func TestNormalizeLimit(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		limit int
		want  int
	}{
		{limit: -1, want: 1000},
		{limit: 0, want: 1000},
		{limit: 1, want: 1},
		{limit: 1000, want: 1000},
		{limit: 2500, want: 2500},
		{limit: maxMySQLRows, want: maxMySQLRows},
		{limit: maxMySQLRows + 1, want: maxMySQLRows},
	} {
		if got := normalizeLimit(test.limit); got != test.want {
			t.Errorf("normalizeLimit(%d) = %d; want %d", test.limit, got, test.want)
		}
	}
}

func TestConnectRejectsInvalidConfig(t *testing.T) {
	t.Parallel()
	if client, err := Connect(nil, Config{Kind: MySQL}); err == nil || client != nil {
		t.Fatalf("Connect(nil) = %v, %v; want nil client and error", client, err)
	}
	if client, err := Connect(context.Background(), Config{Kind: "postgres"}); err == nil || client != nil {
		t.Fatalf("Connect(unsupported) = %v, %v; want nil client and error", client, err)
	}
	for _, database := range []string{"abc", "-1"} {
		if client, err := Connect(context.Background(), Config{Kind: Redis, Database: database}); err == nil || client != nil {
			t.Errorf("Connect(Redis database %q) = %v, %v; want nil client and error", database, client, err)
		}
	}
}

func TestConnectDialErrors(t *testing.T) {
	t.Parallel()
	for _, kind := range []Kind{MySQL, Redis} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			dialErr := errors.New("SSH tunnel unavailable")
			client, err := Connect(context.Background(), Config{
				Kind:    kind,
				Timeout: time.Second,
				Dial: func(context.Context, string, string) (net.Conn, error) {
					return nil, dialErr
				},
			})
			if client != nil {
				_ = client.Close()
				t.Fatal("Connect returned a client after dial failure")
			}
			if !errors.Is(err, dialErr) {
				t.Fatalf("Connect error = %v; want wrapped dial error", err)
			}
			if !strings.Contains(strings.ToLower(err.Error()), "ping "+string(kind)) {
				t.Fatalf("Connect error = %q; want ping operation and database kind", err)
			}
		})
	}
}

func TestRedisDatabase(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		input string
		want  int
	}{
		{input: "", want: 0},
		{input: " 0 ", want: 0},
		{input: "12", want: 12},
	} {
		got, err := redisDatabase(test.input)
		if err != nil || got != test.want {
			t.Errorf("redisDatabase(%q) = %d, %v; want %d, nil", test.input, got, err, test.want)
		}
	}
}

func TestTLSServerName(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		address    string
		configured string
		want       string
	}{
		{address: "db.example:3306", want: "db.example"},
		{address: "[2001:db8::1]:6379", want: "2001:db8::1"},
		{address: "db.example:3306", configured: " certificate.example ", want: "certificate.example"},
	} {
		got, err := tlsServerName(test.address, test.configured)
		if err != nil || got != test.want {
			t.Errorf("tlsServerName(%q, %q) = %q, %v; want %q, nil", test.address, test.configured, got, err, test.want)
		}
	}
	if _, err := tlsServerName(":3306", ""); err == nil {
		t.Fatal("tlsServerName accepted an empty host")
	}
}

func TestClientNilAndCommandContext(t *testing.T) {
	t.Parallel()
	var client *Client
	if err := client.Close(); err != nil {
		t.Fatalf("nil Close: %v", err)
	}
	if client.Kind() != "" {
		t.Fatalf("nil Kind = %q; want empty", client.Kind())
	}
	if _, err := client.Query(context.Background(), "SELECT 1", 0); !errors.Is(err, errClientClosed) {
		t.Fatalf("nil Query error = %v; want errClientClosed", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	active := &Client{timeout: time.Second}
	commandCtx, commandCancel, err := active.commandContext(ctx)
	if err != nil {
		t.Fatalf("commandContext: %v", err)
	}
	defer commandCancel()
	if !errors.Is(commandCtx.Err(), context.Canceled) {
		t.Fatalf("commandContext error = %v; want context.Canceled", commandCtx.Err())
	}
}

func TestClientCommandGateCancellationAndClose(t *testing.T) {
	client := &Client{timeout: time.Second}
	_, activeCancel, err := client.beginCommand(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	queuedCtx, cancelQueued := context.WithCancel(context.Background())
	queuedDone := make(chan error, 1)
	go func() {
		_, _, err := client.beginCommand(queuedCtx)
		queuedDone <- err
	}()
	cancelQueued()
	select {
	case err := <-queuedDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("queued command error = %v; want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled command remained queued")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- client.Close() }()
	<-client.closed
	lateDone := make(chan error, 1)
	go func() {
		_, _, err := client.beginCommand(context.Background())
		lateDone <- err
	}()
	select {
	case err := <-lateDone:
		if !errors.Is(err, errClientClosed) {
			t.Fatalf("command after Close error = %v; want errClientClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("command after Close remained queued")
	}

	client.endCommand(activeCancel)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not finish after the active command")
	}
}

func TestRegistrationName(t *testing.T) {
	t.Parallel()
	first, err := registrationName("test")
	if err != nil {
		t.Fatalf("registrationName: %v", err)
	}
	second, err := registrationName("test")
	if err != nil {
		t.Fatalf("registrationName: %v", err)
	}
	if first == second || !strings.HasPrefix(first, "motty-test-") {
		t.Fatalf("registration names = %q, %q; want unique prefixed names", first, second)
	}
}
