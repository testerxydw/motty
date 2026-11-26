package dbclient

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fakeRedisStep struct {
	args  []string
	reply string
}

type fakeRedisHandler func([]string) (string, error)

func startFakeRedis(t *testing.T, steps []fakeRedisStep) net.Conn {
	t.Helper()
	return startFakeRedisHandler(t, func(args []string) (string, error) {
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			return "-ERR unknown command 'hello'\r\n", nil
		case "AUTH", "SELECT", "CLIENT":
			return "+OK\r\n", nil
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
}

func startFakeRedisHandler(t *testing.T, handler fakeRedisHandler) net.Conn {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- serveFakeRedis(serverConn, handler)
	}()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.ErrClosedPipe) {
				t.Errorf("fake Redis server: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("fake Redis server did not stop")
		}
	})
	return clientConn
}

func serveFakeRedis(conn net.Conn, handler fakeRedisHandler) error {
	reader := bufio.NewReader(conn)
	for {
		args, err := readRedisCommand(reader)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		reply, err := handler(args)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(conn, reply); err != nil {
			return err
		}
		if strings.EqualFold(args[0], "QUIT") {
			return nil
		}
	}
}

func readRedisCommand(reader *bufio.Reader) ([]string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if len(line) < 3 || line[0] != '*' || !strings.HasSuffix(line, "\r\n") {
		return nil, fmt.Errorf("invalid Redis array header %q", line)
	}
	count, err := strconv.Atoi(strings.TrimSpace(line[1:]))
	if err != nil || count < 0 {
		return nil, fmt.Errorf("invalid Redis array count %q", line)
	}
	args := make([]string, count)
	for i := range args {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		if len(line) < 3 || line[0] != '$' || !strings.HasSuffix(line, "\r\n") {
			return nil, fmt.Errorf("invalid Redis bulk header %q", line)
		}
		length, err := strconv.Atoi(strings.TrimSpace(line[1:]))
		if err != nil || length < 0 {
			return nil, fmt.Errorf("invalid Redis bulk length %q", line)
		}
		value := make([]byte, length+2)
		if _, err := io.ReadFull(reader, value); err != nil {
			return nil, err
		}
		if string(value[length:]) != "\r\n" {
			return nil, errors.New("invalid Redis bulk terminator")
		}
		args[i] = string(value[:length])
	}
	return args, nil
}

func redisBulk(value string) string {
	return "$" + strconv.Itoa(len(value)) + "\r\n" + value + "\r\n"
}

func redisArray(values ...string) string {
	var reply strings.Builder
	reply.WriteString("*" + strconv.Itoa(len(values)) + "\r\n")
	for _, value := range values {
		reply.WriteString(redisBulk(value))
	}
	return reply.String()
}
