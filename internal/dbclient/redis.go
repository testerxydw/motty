package dbclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/redis/go-redis/v9"
)

func connectRedis(ctx context.Context, cfg Config) (*Client, error) {
	options, err := redisOptions(cfg)
	if err != nil {
		return nil, err
	}
	connections := &redisConnectionTracker{dialer: options.Dialer}
	if connections.dialer == nil {
		connections.dialer = options.NewDialer()
	}
	options.Dialer = connections.dial
	redisClient := redis.NewClient(options)
	client := &Client{kind: Redis, redis: redisClient, redisConns: connections, timeout: cfg.Timeout}
	ready := false
	defer func() {
		if !ready {
			_ = client.Close()
		}
	}()

	pingCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	_, err = doRedis(pingCtx, redisClient, contextNeedsInterrupt(ctx), connections.closeActive, "PING")
	cancel()
	if err != nil {
		return nil, fmt.Errorf("dbclient: ping Redis %s: %w", cfg.Address, err)
	}
	ready = true
	return client, nil
}

func redisOptions(cfg Config) (*redis.Options, error) {
	database, err := redisDatabase(cfg.Database)
	if err != nil {
		return nil, err
	}
	options := &redis.Options{
		Addr:                  cfg.Address,
		Username:              cfg.Username,
		Password:              cfg.Password,
		DB:                    database,
		DialTimeout:           cfg.Timeout,
		ReadTimeout:           cfg.Timeout,
		WriteTimeout:          cfg.Timeout,
		PoolTimeout:           cfg.Timeout,
		ContextTimeoutEnabled: true,
		DisableIdentity:       true,
		MaxRetries:            -1,
		PoolSize:              1,
	}
	if cfg.TLS {
		serverName, err := tlsServerName(cfg.Address, cfg.ServerName)
		if err != nil {
			return nil, err
		}
		options.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: serverName,
		}
	}
	if cfg.Dial != nil {
		dial := cfg.Dial
		tlsConfig := options.TLSConfig
		options.Dialer = func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dial(ctx, network, address)
			if err != nil {
				return nil, err
			}
			if tlsConfig == nil {
				return conn, nil
			}
			tlsConn := tls.Client(conn, tlsConfig)
			if err := tlsConn.HandshakeContext(ctx); err != nil {
				_ = conn.Close()
				return nil, err
			}
			return tlsConn, nil
		}
	}
	return options, nil
}

func (c *Client) queryRedis(ctx context.Context, statement string) (Result, error) {
	return c.redisCommand(ctx, statement, false)
}

func (c *Client) execRedis(ctx context.Context, statement string) (Result, error) {
	return c.redisCommand(ctx, statement, true)
}

func (c *Client) redisCommand(ctx context.Context, statement string, exec bool) (Result, error) {
	if c == nil || c.redis == nil || c.kind != Redis {
		return Result{}, errClientClosed
	}
	c.commandMu.Lock()
	defer c.commandMu.Unlock()
	tokens, err := tokenize(statement)
	if err != nil {
		return Result{}, err
	}
	if len(tokens) == 0 {
		return Result{}, errors.New("dbclient: empty Redis command")
	}
	interruptible := contextNeedsInterrupt(ctx)
	ctx, cancel, err := c.commandContext(ctx)
	if err != nil {
		return Result{}, err
	}
	defer cancel()

	args := make([]any, len(tokens))
	for i, token := range tokens {
		args[i] = token
	}
	parser := newRedisReplyParser()
	command := redis.NewRawWriteToCmd(ctx, parser, args...)
	if err := processRedis(ctx, c.redis, interruptible, command, c.redisConns.closeActive); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		}
		operation := "query"
		if exec {
			operation = "exec"
		}
		return Result{}, fmt.Errorf("dbclient: Redis %s: %w", operation, err)
	}
	value, truncated, err := parser.result()
	if err != nil {
		return Result{}, err
	}
	if value != nil && (value.kind == '-' || value.kind == '!') {
		operation := "query"
		if exec {
			operation = "exec"
		}
		err, _ := value.scalar.(error)
		return Result{}, fmt.Errorf("dbclient: Redis %s: %w", operation, err)
	}
	result := formatRedisReply(value)
	if strings.EqualFold(tokens[0], "SCAN") {
		result = formatRedisScan(value)
	}
	result.Truncated = result.Truncated || truncated
	result.ValueTruncated = parser.valueTruncated
	if exec && value != nil {
		switch value := value.scalar.(type) {
		case int:
			result.Affected = int64(value)
		case int64:
			result.Affected = value
		}
	}
	return result, nil
}

func contextNeedsInterrupt(ctx context.Context) bool {
	if ctx == nil || ctx.Done() == nil {
		return false
	}
	_, hasDeadline := ctx.Deadline()
	return !hasDeadline
}

func doRedis(ctx context.Context, client *redis.Client, interruptible bool, closeActive func(), args ...any) (any, error) {
	command := redis.NewCmd(ctx, args...)
	if err := processRedis(ctx, client, interruptible, command, closeActive); err != nil {
		return nil, err
	}
	return command.Result()
}

func processRedis(ctx context.Context, client *redis.Client, interruptible bool, command redis.Cmder, closeActive func()) error {
	if !interruptible {
		return client.Process(ctx, command)
	}
	type reply struct {
		err error
	}
	done := make(chan reply, 1)
	go func() {
		done <- reply{err: client.Process(ctx, command)}
	}()
	select {
	case result := <-done:
		return result.err
	case <-ctx.Done():
		closeActive()
		<-done
		return ctx.Err()
	}
}

type redisConnectionTracker struct {
	mu     sync.Mutex
	dialer func(context.Context, string, string) (net.Conn, error)
	active net.Conn
}

func (tracker *redisConnectionTracker) dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := tracker.dialer(ctx, network, address)
	if err != nil {
		return nil, err
	}
	tracker.mu.Lock()
	tracker.active = conn
	tracker.mu.Unlock()
	return conn, nil
}

func (tracker *redisConnectionTracker) closeActive() {
	if tracker == nil {
		return
	}
	tracker.mu.Lock()
	conn := tracker.active
	tracker.active = nil
	tracker.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

func redisDatabase(database string) (int, error) {
	database = strings.TrimSpace(database)
	if database == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(database)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("dbclient: invalid Redis database %q", database)
	}
	return value, nil
}

func formatRedisResult(value any) Result {
	switch value := value.(type) {
	case map[string]any:
		return formatRedisMap(value)
	case map[string]string:
		if len(value) > maxRedisRows {
			values := make(map[string]any, maxRedisRows)
			for key, item := range value {
				if len(values) == maxRedisRows {
					break
				}
				values[key] = item
			}
			result := formatRedisMap(values)
			result.Truncated = true
			return result
		}
		values := make(map[string]any, len(value))
		for key, item := range value {
			values[key] = item
		}
		return formatRedisMap(values)
	case []any:
		result := Result{Columns: []string{"Value"}, Rows: make([][]string, 0, min(len(value), maxRedisRows))}
		for i, item := range value {
			if i == maxRedisRows {
				result.Truncated = true
				break
			}
			result.Rows = append(result.Rows, []string{formatRedisCell(item)})
		}
		return result
	case []string:
		result := Result{Columns: []string{"Value"}, Rows: make([][]string, 0, min(len(value), maxRedisRows))}
		for i, item := range value {
			if i == maxRedisRows {
				result.Truncated = true
				break
			}
			result.Rows = append(result.Rows, []string{item})
		}
		return result
	default:
		return Result{Columns: []string{"Value"}, Rows: [][]string{{formatRedisCell(value)}}}
	}
}

func formatRedisMap(values map[string]any) Result {
	keys := make([]string, 0, min(len(values), maxRedisRows))
	for key := range values {
		if len(keys) == maxRedisRows {
			break
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := Result{
		Columns:   []string{"Field", "Value"},
		Rows:      make([][]string, 0, len(keys)),
		Truncated: len(values) > maxRedisRows,
	}
	for _, key := range keys {
		result.Rows = append(result.Rows, []string{key, formatRedisCell(values[key])})
	}
	return result
}

func formatRedisCell(value any) string {
	switch value := value.(type) {
	case []any:
		return formatRedisNested(value)
	case []string:
		return formatRedisNested(value)
	case map[string]any:
		return formatRedisNested(value)
	case map[string]string:
		return formatRedisNested(value)
	default:
		return formatRedisScalar(value)
	}
}

func formatRedisNested(value any) string {
	switch value := value.(type) {
	case []any:
		items := make([]string, 0, min(len(value), maxRedisRows)+1)
		for i, item := range value {
			if i == maxRedisRows {
				items = append(items, redisTruncatedMarker)
				break
			}
			items = append(items, formatRedisNested(item))
		}
		return "[" + strings.Join(items, ", ") + "]"
	case []string:
		items := make([]string, 0, min(len(value), maxRedisRows)+1)
		for i, item := range value {
			if i == maxRedisRows {
				items = append(items, redisTruncatedMarker)
				break
			}
			items = append(items, strconv.Quote(item))
		}
		return "[" + strings.Join(items, ", ") + "]"
	case map[string]any:
		return formatRedisNestedMap(value)
	case map[string]string:
		if len(value) > maxRedisRows {
			values := make(map[string]any, maxRedisRows)
			for key, item := range value {
				if len(values) == maxRedisRows {
					break
				}
				values[key] = item
			}
			return formatRedisNestedMap(values)
		}
		values := make(map[string]any, len(value))
		for key, item := range value {
			values[key] = item
		}
		return formatRedisNestedMap(values)
	default:
		return formatRedisNestedScalar(value)
	}
}

func formatRedisNestedMap(values map[string]any) string {
	keys := make([]string, 0, min(len(values), maxRedisRows))
	for key := range values {
		if len(keys) == maxRedisRows {
			break
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	items := make([]string, 0, len(keys)+1)
	for _, key := range keys {
		items = append(items, strconv.Quote(key)+": "+formatRedisNested(values[key]))
	}
	if len(values) > maxRedisRows {
		items = append(items, redisTruncatedMarker)
	}
	return "{" + strings.Join(items, ", ") + "}"
}

func formatRedisScalar(value any) string {
	switch value := value.(type) {
	case nil:
		return "NULL"
	case string:
		return value
	case []byte:
		return string(value)
	default:
		return fmt.Sprint(value)
	}
}

func formatRedisNestedScalar(value any) string {
	switch value := value.(type) {
	case string:
		return strconv.Quote(value)
	case []byte:
		return strconv.Quote(string(value))
	default:
		return formatRedisScalar(value)
	}
}
