package dbclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFormatRedisResultScalars(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		value any
		want  Result
	}{
		{name: "string", value: "hello", want: Result{Columns: []string{"Value"}, Rows: [][]string{{"hello"}}}},
		{name: "integer", value: int64(42), want: Result{Columns: []string{"Value"}, Rows: [][]string{{"42"}}}},
		{name: "nil", value: nil, want: Result{Columns: []string{"Value"}, Rows: [][]string{{"NULL"}}}},
		{name: "bulk", value: []byte("bulk value"), want: Result{Columns: []string{"Value"}, Rows: [][]string{{"bulk value"}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := formatRedisResult(test.value); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("formatRedisResult(%#v) = %#v; want %#v", test.value, got, test.want)
			}
		})
	}
}

func TestFormatRedisResultArrayAndMap(t *testing.T) {
	t.Parallel()
	array := []any{
		"first",
		int64(2),
		nil,
		[]byte("bulk"),
		[]any{"nested", int64(3)},
		map[string]any{"z": "last", "a": "first"},
	}
	wantArray := Result{
		Columns: []string{"Value"},
		Rows: [][]string{
			{"first"},
			{"2"},
			{"NULL"},
			{"bulk"},
			{`["nested", 3]`},
			{`{"a": "first", "z": "last"}`},
		},
	}
	if got := formatRedisResult(array); !reflect.DeepEqual(got, wantArray) {
		t.Fatalf("array result = %#v; want %#v", got, wantArray)
	}

	values := map[string]any{"z": int64(2), "a": "first", "missing": nil}
	wantMap := Result{
		Columns: []string{"Field", "Value"},
		Rows:    [][]string{{"a", "first"}, {"missing", "NULL"}, {"z", "2"}},
	}
	if got := formatRedisResult(values); !reflect.DeepEqual(got, wantMap) {
		t.Fatalf("map result = %#v; want %#v", got, wantMap)
	}

	stringMap := map[string]string{"field": "value"}
	wantStringMap := Result{Columns: []string{"Field", "Value"}, Rows: [][]string{{"field", "value"}}}
	if got := formatRedisResult(stringMap); !reflect.DeepEqual(got, wantStringMap) {
		t.Fatalf("string map result = %#v; want %#v", got, wantStringMap)
	}

	wantEmpty := Result{Columns: []string{"Value"}, Rows: [][]string{}}
	if got := formatRedisResult([]any{}); !reflect.DeepEqual(got, wantEmpty) {
		t.Fatalf("empty array result = %#v; want %#v", got, wantEmpty)
	}
}

func TestRedisFakeCommandsAndDefaults(t *testing.T) {
	steps := []fakeRedisStep{
		{args: []string{"LRANGE", "list", "0", "-1"}, reply: redisArray("one", "two", "three")},
		{args: []string{"GET", "name"}, reply: redisBulk("Motty")},
		{args: []string{"INCR", "counter"}, reply: ":42\r\n"},
		{args: []string{"GET", "missing"}, reply: "$-1\r\n"},
		{args: []string{"SET", "key with space", "value with 'quote", `C:\tmp`}, reply: "+OK\r\n"},
		{args: []string{"DEL", "list"}, reply: ":2\r\n"},
		{args: []string{"HGETALL", "hash"}, reply: redisArray("field", "value")},
		{args: []string{"NOTACOMMAND"}, reply: "-ERR unknown command 'notacommand'\r\n"},
	}
	conn := startFakeRedis(t, steps)
	var dialedNetwork, dialedAddress string
	client, err := Connect(context.Background(), Config{
		Kind:     Redis,
		Database: "2",
		Username: "tester",
		Password: "secret",
		Timeout:  2 * time.Second,
		Dial: func(_ context.Context, network, address string) (net.Conn, error) {
			dialedNetwork, dialedAddress = network, address
			return conn, nil
		},
	})
	if err != nil {
		t.Fatalf("Connect Redis: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if dialedAddress != "127.0.0.1:6379" || dialedNetwork != "tcp" {
		t.Fatalf("Redis dial = %q %q; want tcp and default address", dialedNetwork, dialedAddress)
	}
	options := client.redis.Options()
	if options.DB != 2 || options.Username != "tester" || options.Password != "secret" {
		t.Fatalf("Redis options db/user = %d/%q; want 2/tester", options.DB, options.Username)
	}
	if options.PoolSize != 1 || options.DialTimeout != 2*time.Second || options.ReadTimeout != 2*time.Second || options.WriteTimeout != 2*time.Second {
		t.Fatalf("Redis pool/timeouts were not configured: %#v", options)
	}
	if client.Kind() != Redis {
		t.Fatalf("Kind = %q; want redis", client.Kind())
	}

	result, err := client.Query(context.Background(), "LRANGE list 0 -1", 1)
	if err != nil {
		t.Fatalf("Query LRANGE: %v", err)
	}
	want := Result{Columns: []string{"Value"}, Rows: [][]string{{"one"}, {"two"}, {"three"}}}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("LRANGE result = %#v; want all three rows without core truncation", result)
	}

	result, err = client.Query(context.Background(), "GET name", 0)
	if err != nil || !reflect.DeepEqual(result.Rows, [][]string{{"Motty"}}) {
		t.Fatalf("GET result = %#v, %v; want Motty", result, err)
	}
	result, err = client.Query(context.Background(), "INCR counter", 0)
	if err != nil || !reflect.DeepEqual(result.Rows, [][]string{{"42"}}) {
		t.Fatalf("INCR result = %#v, %v; want 42", result, err)
	}
	result, err = client.Query(context.Background(), "GET missing", 0)
	if err != nil || !reflect.DeepEqual(result.Rows, [][]string{{"NULL"}}) {
		t.Fatalf("missing GET result = %#v, %v; want NULL", result, err)
	}

	result, err = client.Exec(context.Background(), `SET "key with space" 'value with \'quote' C:\\tmp`)
	if err != nil || !reflect.DeepEqual(result.Rows, [][]string{{"OK"}}) {
		t.Fatalf("SET result = %#v, %v; want OK", result, err)
	}
	result, err = client.Exec(context.Background(), "DEL list")
	if err != nil || result.Affected != 2 {
		t.Fatalf("DEL result = %#v, %v; want affected 2", result, err)
	}
	result, err = client.Query(context.Background(), "HGETALL hash", 0)
	if err != nil || !reflect.DeepEqual(result, Result{Columns: []string{"Value"}, Rows: [][]string{{"field"}, {"value"}}}) {
		t.Fatalf("HGETALL result = %#v, %v; want RESP2 array", result, err)
	}
	if _, err := client.Query(context.Background(), "NOTACOMMAND", 0); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("invalid command error = %v; want server error", err)
	}
	if _, err := client.Query(context.Background(), " \t", 0); err == nil {
		t.Fatal("empty Redis Query returned no error")
	}
	if _, err := client.Query(context.Background(), `SET "open`, 0); err == nil {
		t.Fatal("incomplete Redis Query returned no error")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Query(ctx, "GET name", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Query error = %v; want context.Canceled", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close Redis: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("second Close Redis: %v", err)
	}
}

func TestRedisUsesOneConnectionForDatabaseAndTransaction(t *testing.T) {
	t.Parallel()
	steps := []fakeRedisStep{
		{args: []string{"SELECT", "2"}, reply: "+OK\r\n"},
		{args: []string{"MULTI"}, reply: "+OK\r\n"},
		{args: []string{"SET", "session", "value"}, reply: "+QUEUED\r\n"},
		{args: []string{"EXEC"}, reply: "*1\r\n$2\r\nOK\r\n"},
		{args: []string{"GET", "session"}, reply: redisBulk("value")},
	}
	conn := startFakeRedisHandler(t, func(args []string) (string, error) {
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			return "-ERR unknown command 'hello'\r\n", nil
		case "PING":
			return "+PONG\r\n", nil
		}
		if len(steps) == 0 {
			return "", fmt.Errorf("unexpected Redis command %#v", args)
		}
		step := steps[0]
		steps = steps[1:]
		if !reflect.DeepEqual(args, step.args) {
			return "", fmt.Errorf("Redis command = %#v; want %#v", args, step.args)
		}
		return step.reply, nil
	})
	var dials atomic.Int32
	client, err := Connect(context.Background(), Config{
		Kind: Redis, Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			dials.Add(1)
			return conn, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	for _, statement := range []string{"SELECT 2", "MULTI", "SET session value", "EXEC"} {
		if _, err := client.Exec(context.Background(), statement); err != nil {
			t.Fatalf("Exec %q: %v", statement, err)
		}
	}
	result, err := client.Query(context.Background(), "GET session", 0)
	if err != nil || !reflect.DeepEqual(result.Rows, [][]string{{"value"}}) {
		t.Fatalf("GET after transaction = %#v, %v", result, err)
	}
	if len(steps) != 0 || dials.Load() != 1 {
		t.Fatalf("remaining commands=%d dials=%d; want one session connection", len(steps), dials.Load())
	}
}

func TestRedisTracksSelectedDatabase(t *testing.T) {
	t.Parallel()
	var selects atomic.Int32
	conn := startFakeRedisHandler(t, func(args []string) (string, error) {
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			return "-ERR unknown command 'hello'\r\n", nil
		case "PING":
			return "+PONG\r\n", nil
		case "SELECT":
			selects.Add(1)
			if len(args) != 2 || args[1] == "9" {
				return "-ERR DB index is out of range\r\n", nil
			}
			return "+OK\r\n", nil
		case "GET":
			return redisBulk("value"), nil
		}
		return "", fmt.Errorf("unexpected Redis command %#v", args)
	})
	client, err := Connect(context.Background(), Config{
		Kind: Redis, Database: "1", Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if got := client.RedisDatabase(); got != 1 {
		t.Fatalf("initial Redis database = %d; want 1", got)
	}
	if err := client.SelectRedisDatabase(context.Background(), 2); err != nil || client.RedisDatabase() != 2 {
		t.Fatalf("SelectRedisDatabase(2) error=%v database=%d", err, client.RedisDatabase())
	}
	if _, err := client.Exec(context.Background(), "SELECT 3"); err != nil || client.RedisDatabase() != 3 {
		t.Fatalf("Exec SELECT 3 error=%v database=%d", err, client.RedisDatabase())
	}
	if _, err := client.Query(context.Background(), "select 4", 0); err != nil || client.RedisDatabase() != 4 {
		t.Fatalf("Query select 4 error=%v database=%d", err, client.RedisDatabase())
	}
	before := selects.Load()
	if err := client.SelectRedisDatabase(context.Background(), -1); err == nil || client.RedisDatabase() != 4 {
		t.Fatalf("negative database error=%v database=%d", err, client.RedisDatabase())
	}
	if selects.Load() != before {
		t.Fatal("negative Redis database reached the server")
	}
	if err := client.SelectRedisDatabase(context.Background(), 9); err == nil || !strings.Contains(err.Error(), "out of range") || client.RedisDatabase() != 4 {
		t.Fatalf("rejected database error=%v database=%d", err, client.RedisDatabase())
	}
	var nilClient *Client
	if nilClient.RedisDatabase() != 0 {
		t.Fatal("nil client reported a Redis database")
	}
	if err := nilClient.SelectRedisDatabase(context.Background(), 1); !errors.Is(err, errClientClosed) {
		t.Fatalf("nil SelectRedisDatabase error = %v; want errClientClosed", err)
	}
}

func TestRedisLargeRepliesAreBoundedAndConnectionReusable(t *testing.T) {
	t.Parallel()
	values := make([]string, maxRedisRows+1)
	for i := range values {
		values[i] = fmt.Sprint(i)
	}
	hashValues := make([]string, 2*(maxRedisRows+1))
	for i := range hashValues {
		hashValues[i] = fmt.Sprint(i)
	}
	var zrange strings.Builder
	zrange.WriteString("*1001\r\n")
	for i := 0; i <= maxRedisRows; i++ {
		zrange.WriteString("*2\r\n")
		zrange.WriteString(redisBulk(fmt.Sprintf("member-%d", i)))
		zrange.WriteString(redisBulk(fmt.Sprint(i)))
	}
	steps := []fakeRedisStep{
		{args: []string{"MGET", "key0", "key1", "key2"}, reply: redisArray(values...)},
		{args: []string{"HGETALL", "hash"}, reply: redisArray(hashValues...)},
		{args: []string{"ZRANGE", "zset", "0", "-1", "WITHSCORES"}, reply: zrange.String()},
		{args: []string{"GET", "after-mget"}, reply: redisBulk("next")},
		{args: []string{"GET", "after-hgetall"}, reply: redisBulk("next")},
		{args: []string{"GET", "after-zrange"}, reply: redisBulk("next")},
	}
	conn := startFakeRedis(t, steps)
	client, err := Connect(context.Background(), Config{
		Kind:    Redis,
		Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return conn, nil
		},
	})
	if err != nil {
		t.Fatalf("Connect Redis: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	result, err := client.Query(context.Background(), "MGET key0 key1 key2", 1)
	if err != nil {
		t.Fatalf("Query MGET: %v", err)
	}
	if len(result.Rows) != maxRedisRows || !result.Truncated || result.Rows[0][0] != "0" || result.Rows[maxRedisRows-1][0] != "999" {
		t.Fatalf("MGET returned %d rows, truncated=%v, endpoints=%q/%q", len(result.Rows), result.Truncated, result.Rows[0][0], result.Rows[len(result.Rows)-1][0])
	}

	result, err = client.Query(context.Background(), "HGETALL hash", 0)
	if err != nil {
		t.Fatalf("Query HGETALL: %v", err)
	}
	if len(result.Rows) != maxRedisRows || !result.Truncated || result.Rows[0][0] != "0" || result.Rows[maxRedisRows-1][0] != "999" {
		t.Fatalf("HGETALL returned %d rows, truncated=%v", len(result.Rows), result.Truncated)
	}

	result, err = client.Query(context.Background(), "ZRANGE zset 0 -1 WITHSCORES", 0)
	if err != nil {
		t.Fatalf("Query ZRANGE: %v", err)
	}
	if len(result.Rows) != maxRedisRows || !result.Truncated || result.Rows[0][0] != `["member-0", "0"]` || result.Rows[maxRedisRows-1][0] != `["member-999", "999"]` {
		t.Fatalf("ZRANGE returned %d rows, truncated=%v, first=%q last=%q", len(result.Rows), result.Truncated, result.Rows[0][0], result.Rows[len(result.Rows)-1][0])
	}

	for _, statement := range []string{"GET after-mget", "GET after-hgetall", "GET after-zrange"} {
		result, err = client.Query(context.Background(), statement, 0)
		if err != nil || !reflect.DeepEqual(result.Rows, [][]string{{"next"}}) || result.Truncated {
			t.Fatalf("%s after large reply = %#v, %v", statement, result, err)
		}
	}
}

func TestRedisOversizedCellIsFlaggedAndConnectionRemainsReusable(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("x", maxRedisValueBytes+32)
	steps := []fakeRedisStep{
		{args: []string{"GET", "oversized"}, reply: "$" + fmt.Sprint(len(value)) + "\r\n" + value + "\r\n"},
		{args: []string{"GET", "after-oversized"}, reply: redisBulk("next")},
	}
	conn := startFakeRedis(t, steps)
	client, err := Connect(context.Background(), Config{
		Kind: Redis, Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	result, err := client.Query(context.Background(), "GET oversized", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || !result.ValueTruncated || len(result.Rows[0][0]) != maxRedisValueBytes+len(redisTruncatedMarker) {
		t.Fatalf("oversized result: rows=%d bytes=%d truncated=%v valueTruncated=%v", len(result.Rows), len(result.Rows[0][0]), result.Truncated, result.ValueTruncated)
	}
	result, err = client.Query(context.Background(), "GET after-oversized", 0)
	if err != nil || result.Truncated || result.ValueTruncated || !reflect.DeepEqual(result.Rows, [][]string{{"next"}}) {
		t.Fatalf("next result = %#v, %v", result, err)
	}
}

func TestRedisPingFailure(t *testing.T) {
	conn := startFakeRedisHandler(t, func(args []string) (string, error) {
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			return "-ERR unknown command 'hello'\r\n", nil
		case "PING":
			return "-NOAUTH Authentication required\r\n", nil
		default:
			return "", fmt.Errorf("unexpected Redis command %#v", args)
		}
	})
	client, err := Connect(context.Background(), Config{
		Kind:    Redis,
		Timeout: time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return conn, nil
		},
	})
	if client != nil {
		_ = client.Close()
		t.Fatal("Connect returned a client after Ping failure")
	}
	if err == nil || !strings.Contains(err.Error(), "ping Redis") || !strings.Contains(err.Error(), "NOAUTH") {
		t.Fatalf("Connect error = %v; want clear Ping authentication error", err)
	}
}

func TestRedisCancellationClosesConnectionAndAllowsRedial(t *testing.T) {
	t.Parallel()
	received := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	first := startFakeRedisHandler(t, func(args []string) (string, error) {
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			return "-ERR unknown command 'hello'\r\n", nil
		case "PING":
			return "+PONG\r\n", nil
		case "GET":
			once.Do(func() { close(received) })
			<-release
			return redisBulk("late"), nil
		default:
			return "", fmt.Errorf("unexpected Redis command %#v", args)
		}
	})
	t.Cleanup(func() { close(release) })
	second := startFakeRedisHandler(t, func(args []string) (string, error) {
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			return "-ERR unknown command 'hello'\r\n", nil
		case "PING":
			return "+PONG\r\n", nil
		case "GET":
			return redisBulk("next"), nil
		default:
			return "", fmt.Errorf("unexpected Redis command %#v", args)
		}
	})
	var dials atomic.Int32
	client, err := Connect(context.Background(), Config{
		Kind: Redis, Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			if dials.Add(1) == 1 {
				return first, nil
			}
			return second, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := client.Query(ctx, "GET blocked", 0)
		done <- err
	}()
	select {
	case <-received:
	case <-time.After(time.Second):
		t.Fatal("Redis server did not receive GET")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled Query error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Redis cancellation waited for the blocked socket")
	}
	result, err := client.Query(context.Background(), "GET after-cancel", 0)
	if err != nil || !reflect.DeepEqual(result.Rows, [][]string{{"next"}}) || dials.Load() != 2 {
		t.Fatalf("Query after cancellation = %#v, %v; dials=%d", result, err, dials.Load())
	}
}

func TestRedisCommandCancellationAndDeadline(t *testing.T) {
	for _, test := range []struct {
		name    string
		timeout bool
		want    error
	}{
		{name: "cancel", want: context.Canceled},
		{name: "deadline", timeout: true, want: context.DeadlineExceeded},
	} {
		t.Run(test.name, func(t *testing.T) {
			received := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once
			conn := startFakeRedisHandler(t, func(args []string) (string, error) {
				switch strings.ToUpper(args[0]) {
				case "HELLO":
					return "-ERR unknown command 'hello'\r\n", nil
				case "PING":
					return "+PONG\r\n", nil
				case "GET":
					once.Do(func() { close(received) })
					<-release
					return redisBulk("late"), nil
				default:
					return "", fmt.Errorf("unexpected Redis command %#v", args)
				}
			})
			t.Cleanup(func() { close(release) })
			client, err := Connect(context.Background(), Config{
				Kind:    Redis,
				Timeout: 2 * time.Second,
				Dial: func(context.Context, string, string) (net.Conn, error) {
					return conn, nil
				},
			})
			if err != nil {
				t.Fatalf("Connect Redis: %v", err)
			}
			t.Cleanup(func() { _ = client.Close() })

			ctx, cancel := context.WithCancel(context.Background())
			if test.timeout {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
			}
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, err := client.Query(ctx, "GET blocked", 0)
				done <- err
			}()
			select {
			case <-received:
			case <-time.After(time.Second):
				t.Fatal("Redis server did not receive GET")
			}
			if !test.timeout {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, test.want) {
					t.Fatalf("blocked Query error = %v; want %v", err, test.want)
				}
			case <-time.After(time.Second):
				t.Fatal("Redis Query did not stop after context completion")
			}
		})
	}
}
