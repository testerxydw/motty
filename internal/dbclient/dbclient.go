// Package dbclient provides small MySQL and Redis clients for Motty.
package dbclient

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

const (
	// MySQL selects the MySQL protocol.
	MySQL Kind = "mysql"
	// Redis selects the Redis protocol.
	Redis Kind = "redis"

	defaultTimeout  = 15 * time.Second
	defaultRowLimit = 1000
	maxMySQLRows    = 10000
)

var errClientClosed = errors.New("dbclient: client is closed")

// Kind identifies a supported database protocol.
type Kind string

// Config describes a database connection. Database is a MySQL schema name or
// a numeric Redis database; an empty value selects the server default.
type Config struct {
	Kind       Kind
	Address    string
	Database   string
	Username   string
	Password   string
	TLS        bool
	ServerName string
	Timeout    time.Duration
	Dial       func(context.Context, string, string) (net.Conn, error)
}

// Result is a database-neutral tabular result.
type Result struct {
	Columns   []string
	Rows      [][]string
	Nulls     [][]bool
	MatchRows [][]any
	// KeyColumns lists a non-null primary or unique key that uniquely locates
	// a row in the source table when all columns are present in Columns.
	KeyColumns []string
	// NestedCells marks cells encoded as nested values rather than scalar text.
	// Keys are zero-based row and column indexes.
	NestedCells map[[2]int]bool
	// ValueTruncated reports that a displayed cell lost data and cannot safely
	// identify the original row for an update or delete.
	ValueTruncated bool
	Affected       int64
	Notice         string
	Cursor         string
	Truncated      bool
}

// Client owns either a MySQL or Redis client.
type Client struct {
	kind         Kind
	mysql        *sql.DB
	mysqlConn    *sql.Conn
	redis        *redis.Client
	redisOptions *redis.Options
	redisConns   *redisConnectionTracker
	redisDB      atomic.Int32
	tlsConfig    string
	dialConfig   string
	timeout      time.Duration
	closeOnce    sync.Once
	commandInit  sync.Once
	commandGate  chan struct{}
	closed       chan struct{}
	closeErr     error
}

// Connect opens a connection and verifies it with Ping.
func Connect(ctx context.Context, cfg Config) (*Client, error) {
	if ctx == nil {
		return nil, errors.New("dbclient: nil context")
	}
	cfg = normalizeConfig(cfg)
	switch cfg.Kind {
	case MySQL:
		return connectMySQL(ctx, cfg)
	case Redis:
		return connectRedis(ctx, cfg)
	default:
		return nil, fmt.Errorf("dbclient: unsupported database kind %q", cfg.Kind)
	}
}

// Close releases the underlying client and is safe to call repeatedly.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.closeOnce.Do(func() {
		c.initCommands()
		close(c.closed)
		<-c.commandGate
		defer func() { c.commandGate <- struct{}{} }()
		switch {
		case c.mysql != nil:
			if c.mysqlConn != nil {
				c.closeErr = errors.Join(c.closeErr, c.mysqlConn.Close())
			}
			c.closeErr = errors.Join(c.closeErr, c.mysql.Close())
		case c.redis != nil:
			c.closeErr = c.redis.Close()
		}
		if c.tlsConfig != "" {
			mysqldriver.DeregisterTLSConfig(c.tlsConfig)
		}
		if c.dialConfig != "" {
			mysqldriver.DeregisterDialContext(c.dialConfig)
		}
	})
	return c.closeErr
}

// Kind returns the database protocol of the client.
func (c *Client) Kind() Kind {
	if c == nil {
		return ""
	}
	return c.kind
}

// Query executes a statement and returns a database-neutral result.
func (c *Client) Query(ctx context.Context, statement string, limit int) (Result, error) {
	if c == nil {
		return Result{}, errClientClosed
	}
	switch c.kind {
	case MySQL:
		return c.queryMySQL(ctx, statement, limit)
	case Redis:
		return c.queryRedis(ctx, statement)
	default:
		return Result{}, errClientClosed
	}
}

// ExecParams executes a MySQL statement with bound parameters.
func (c *Client) ExecParams(ctx context.Context, statement string, args ...any) (Result, error) {
	if c == nil || c.kind != MySQL {
		return Result{}, errClientClosed
	}
	return c.execMySQL(ctx, statement, args...)
}

// Exec executes a statement without returning MySQL rows.
func (c *Client) Exec(ctx context.Context, statement string) (Result, error) {
	if c == nil {
		return Result{}, errClientClosed
	}
	switch c.kind {
	case MySQL:
		return c.execMySQL(ctx, statement)
	case Redis:
		return c.execRedis(ctx, statement)
	default:
		return Result{}, errClientClosed
	}
}

// ConnectionID returns the server-side id of the connection this client uses,
// so a session list can tell the current connection apart from other clients.
func (c *Client) ConnectionID(ctx context.Context) (string, error) {
	statement := "SELECT CONNECTION_ID()"
	if c == nil {
		return "", errClientClosed
	}
	if c.kind == Redis {
		statement = "CLIENT ID"
	}
	result, err := c.Query(ctx, statement, 1)
	if err != nil {
		return "", err
	}
	if len(result.Rows) != 1 || len(result.Rows[0]) == 0 {
		return "", errors.New("dbclient: connection id is unavailable")
	}
	return strings.TrimSpace(result.Rows[0][0]), nil
}

func normalizeConfig(cfg Config) Config {
	if cfg.Address == "" {
		if cfg.Kind == MySQL {
			cfg.Address = "127.0.0.1:3306"
		} else if cfg.Kind == Redis {
			cfg.Address = "127.0.0.1:6379"
		}
	}
	cfg.Address = strings.TrimSpace(cfg.Address)
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	return cfg
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return defaultRowLimit
	}
	return min(limit, maxMySQLRows)
}

func (c *Client) initCommands() {
	c.commandInit.Do(func() {
		c.commandGate = make(chan struct{}, 1)
		c.commandGate <- struct{}{}
		c.closed = make(chan struct{})
	})
}

func (c *Client) beginCommand(ctx context.Context) (context.Context, context.CancelFunc, error) {
	ctx, cancel, err := c.commandContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	c.initCommands()
	select {
	case <-c.commandGate:
	case <-ctx.Done():
		cancel()
		return nil, nil, ctx.Err()
	case <-c.closed:
		cancel()
		return nil, nil, errClientClosed
	}
	select {
	case <-c.closed:
		c.commandGate <- struct{}{}
		cancel()
		return nil, nil, errClientClosed
	default:
	}
	if err := ctx.Err(); err != nil {
		c.commandGate <- struct{}{}
		cancel()
		return nil, nil, err
	}
	return ctx, cancel, nil
}

func (c *Client) endCommand(cancel context.CancelFunc) {
	cancel()
	c.commandGate <- struct{}{}
}

func (c *Client) commandContext(ctx context.Context) (context.Context, context.CancelFunc, error) {
	if ctx == nil {
		return nil, nil, errors.New("dbclient: nil context")
	}
	if c == nil {
		return nil, nil, errClientClosed
	}
	timeout := c.timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	return ctx, cancel, nil
}

func registrationName(prefix string) (string, error) {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("dbclient: generate %s registration name: %w", prefix, err)
	}
	return "motty-" + prefix + "-" + hex.EncodeToString(id[:]), nil
}

func tlsServerName(address, configured string) (string, error) {
	if configured = strings.TrimSpace(configured); configured != "" {
		return configured, nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = strings.Trim(address, "[]")
	}
	if host == "" {
		return "", fmt.Errorf("dbclient: TLS requires ServerName for address %q", address)
	}
	return host, nil
}
