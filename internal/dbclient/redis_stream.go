package dbclient

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/redis/go-redis/v9"
)

// Monitor streams Redis MONITOR lines until ctx ends, handler returns false or
// the connection breaks. It opens its own connection from the client's dialer,
// so the pooled connection and the command gate stay untouched.
func (c *Client) Monitor(ctx context.Context, handler func(line string) bool) error {
	if c == nil || c.kind != Redis || c.redisOptions == nil {
		return errClientClosed
	}
	if ctx == nil {
		return errors.New("dbclient: nil context")
	}
	conn, err := c.openRedisStream(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	reader := bufio.NewReader(conn)
	if err := redisStreamAuth(reader, conn, c.redisOptions); err != nil {
		return err
	}
	if err := writeRedisCommand(conn, "MONITOR"); err != nil {
		return fmt.Errorf("dbclient: Redis monitor: %w", err)
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("dbclient: Redis monitor: %w", err)
		}
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		switch {
		case line == "":
			continue
		case line[0] == '-':
			return fmt.Errorf("dbclient: Redis monitor: %s", line[1:])
		case line[0] == '+':
			line = line[1:]
		default:
			continue
		}
		// MONITOR first answers +OK; every later line is one server command.
		if strings.EqualFold(line, "OK") {
			continue
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if !handler(line) {
			return nil
		}
	}
}

// Subscribe streams messages of channel until ctx ends, handler returns false or
// the subscription breaks. Each line is "channel: payload".
func (c *Client) Subscribe(ctx context.Context, channel string, handler func(line string) bool) error {
	if c == nil || c.redis == nil || c.kind != Redis {
		return errClientClosed
	}
	if ctx == nil {
		return errors.New("dbclient: nil context")
	}
	channel = strings.TrimSpace(channel)
	if channel == "" {
		return errors.New("dbclient: empty Redis channel")
	}
	pubsub, closeClient := c.redisSubscription(ctx, channel)
	defer closeClient()
	defer pubsub.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = pubsub.Close()
		case <-done:
		}
	}()
	if _, err := pubsub.Receive(ctx); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return fmt.Errorf("dbclient: Redis subscribe: %w", err)
	}
	for {
		message, err := pubsub.ReceiveMessage(ctx)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("dbclient: Redis subscribe: %w", err)
		}
		if !handler(message.Channel + ": " + message.Payload) {
			return nil
		}
	}
}

func (c *Client) redisSubscription(ctx context.Context, channel string) (*redis.PubSub, func()) {
	if dialer := c.redisStreamDialer(); c.redisConns != nil && dialer != nil && c.redisOptions != nil {
		options := *c.redisOptions
		options.Dialer = dialer
		streamClient := redis.NewClient(&options)
		return streamClient.Subscribe(ctx, channel), func() { _ = streamClient.Close() }
	}
	return c.redis.Subscribe(ctx, channel), func() {}
}

func (c *Client) redisStreamDialer() func(context.Context, string, string) (net.Conn, error) {
	if c.redisConns != nil {
		if dialer := c.redisConns.streamDialer(); dialer != nil {
			return dialer
		}
	}
	if c.redisOptions == nil {
		return nil
	}
	dialer := c.redisOptions.Dialer
	if dialer == nil {
		dialer = c.redisOptions.NewDialer()
	}
	return dialer
}

func (c *Client) openRedisStream(ctx context.Context) (net.Conn, error) {
	dialer := c.redisStreamDialer()
	if dialer == nil {
		return nil, fmt.Errorf("dbclient: Redis stream dial: missing dialer")
	}
	conn, err := dialer(ctx, "tcp", c.redisOptions.Addr)
	if err != nil {
		return nil, fmt.Errorf("dbclient: Redis stream dial: %w", err)
	}
	return conn, nil
}

// redisStreamAuth repeats the AUTH handshake go-redis runs on pooled
// connections, so MONITOR works against servers that require a password.
func redisStreamAuth(reader *bufio.Reader, conn net.Conn, options *redis.Options) error {
	if options.Password == "" {
		return nil
	}
	args := []string{"AUTH"}
	if options.Username != "" {
		args = append(args, options.Username)
	}
	args = append(args, options.Password)
	if err := writeRedisCommand(conn, args...); err != nil {
		return fmt.Errorf("dbclient: Redis auth: %w", err)
	}
	reply, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("dbclient: Redis auth: %w", err)
	}
	if strings.HasPrefix(reply, "-") {
		return fmt.Errorf("dbclient: Redis auth: %s", strings.TrimSpace(reply[1:]))
	}
	return nil
}

func writeRedisCommand(conn net.Conn, args ...string) error {
	var data bytes.Buffer
	fmt.Fprintf(&data, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&data, "$%d\r\n%s\r\n", len(arg), arg)
	}
	_, err := conn.Write(data.Bytes())
	return err
}
