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
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

const (
	// MySQL selects the MySQL protocol.
	MySQL Kind = "mysql"
	// Redis selects the Redis protocol.
	Redis Kind = "redis"

	defaultTimeout = 15 * time.Second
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
	kind       Kind
	mysql      *sql.DB
	mysqlConn  *sql.Conn
	redis      *redis.Client
	redisConns *redisConnectionTracker
	tlsConfig  string
	dialConfig string
	timeout    time.Duration
	closeOnce  sync.Once
	commandMu  sync.Mutex
	closeErr   error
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
		c.commandMu.Lock()
		defer c.commandMu.Unlock()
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
		return 1000
	}
	return limit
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
