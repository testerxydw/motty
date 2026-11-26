package dbclient

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"testing"
	"time"
)

type fakeMySQLColumn struct {
	name string
	typ  byte
}

type fakeMySQLValue struct {
	text string
	null bool
}

type fakeMySQLReply struct {
	columns  []fakeMySQLColumn
	rows     [][]fakeMySQLValue
	affected int64
	failure  string
	blockAt  int
	blocked  chan struct{}
}

type fakeMySQLStep struct {
	query string
	reply fakeMySQLReply
}

func startFakeMySQL(t *testing.T, ping fakeMySQLReply, steps []fakeMySQLStep) net.Conn {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- serveFakeMySQL(serverConn, ping, steps, stop)
	}()
	t.Cleanup(func() {
		close(stop)
		_ = clientConn.Close()
		_ = serverConn.Close()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) && !errors.Is(err, net.ErrClosed) {
				t.Errorf("fake MySQL server: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("fake MySQL server did not stop")
		}
	})
	return clientConn
}

func serveFakeMySQL(conn net.Conn, ping fakeMySQLReply, steps []fakeMySQLStep, stop <-chan struct{}) error {
	if err := writeMySQLGreeting(conn); err != nil {
		return err
	}
	if _, err := readMySQLPacket(conn, 1); err != nil {
		return err
	}
	if err := writeMySQLOK(conn, 2, 0); err != nil {
		return err
	}

	for {
		packet, err := readMySQLPacket(conn, 0)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		if len(packet) == 0 {
			return errors.New("empty MySQL command packet")
		}
		switch packet[0] {
		case 0x01:
			return nil
		case 0x02:
			if err := writeMySQLOK(conn, 1, 0); err != nil {
				return err
			}
		case 0x0e:
			if ping.failure != "" {
				if err := writeMySQLError(conn, 1, 1045, ping.failure); err != nil {
					return err
				}
			} else if err := writeMySQLOK(conn, 1, 0); err != nil {
				return err
			}
		case 0x03:
			if len(steps) == 0 {
				return fmt.Errorf("unexpected MySQL query %q", packet[1:])
			}
			step := steps[0]
			steps = steps[1:]
			query := string(packet[1:])
			if query != step.query {
				return fmt.Errorf("MySQL query = %q; want %q", query, step.query)
			}
			if step.reply.failure != "" {
				if err := writeMySQLError(conn, 1, 1064, step.reply.failure); err != nil {
					return err
				}
			} else if len(step.reply.columns) == 0 {
				if err := writeMySQLOK(conn, 1, step.reply.affected); err != nil {
					return err
				}
			} else if err := writeMySQLResult(conn, step.reply, stop); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported MySQL command %d", packet[0])
		}
	}
}

func writeMySQLGreeting(conn net.Conn) error {
	capabilities := uint32(0x02aa20d)
	payload := []byte{0x0a}
	payload = append(payload, []byte("8.0.0-motty-test\x00")...)
	payload = append(payload, 1, 0, 0, 0)
	payload = append(payload, []byte("abcdefgh")...)
	payload = append(payload, 0)
	payload = binary.LittleEndian.AppendUint16(payload, uint16(capabilities))
	payload = append(payload, 45)
	payload = binary.LittleEndian.AppendUint16(payload, 2)
	payload = binary.LittleEndian.AppendUint16(payload, uint16(capabilities>>16))
	payload = append(payload, 21)
	payload = append(payload, make([]byte, 10)...)
	payload = append(payload, []byte("ijklmnopqrst\x00")...)
	payload = append(payload, []byte("mysql_native_password\x00")...)
	return writeMySQLPacket(conn, 0, payload)
}

func writeMySQLOK(conn net.Conn, sequence byte, affected int64) error {
	payload := []byte{0x00}
	payload = appendLenencInt(payload, uint64(affected))
	payload = append(payload, 0)
	payload = append(payload, 2, 0, 0, 0)
	return writeMySQLPacket(conn, sequence, payload)
}

func writeMySQLError(conn net.Conn, sequence byte, code uint16, message string) error {
	payload := []byte{0xff, byte(code), byte(code >> 8), '#', 'H', 'Y', '0', '0', '0'}
	payload = append(payload, message...)
	return writeMySQLPacket(conn, sequence, payload)
}

func writeMySQLResult(conn net.Conn, reply fakeMySQLReply, stop <-chan struct{}) error {
	sequence := byte(1)
	count := appendLenencInt(nil, uint64(len(reply.columns)))
	if err := writeMySQLPacket(conn, sequence, count); err != nil {
		return err
	}
	sequence++
	for _, column := range reply.columns {
		payload := []byte{}
		for _, value := range []string{"def", "", "", "", column.name, ""} {
			payload = appendLenencString(payload, value)
		}
		payload = append(payload, 0x0c)
		payload = binary.LittleEndian.AppendUint16(payload, 45)
		payload = binary.LittleEndian.AppendUint32(payload, 1024)
		payload = append(payload, column.typ)
		payload = append(payload, 0, 0, 0, 0, 0)
		if err := writeMySQLPacket(conn, sequence, payload); err != nil {
			return err
		}
		sequence++
	}
	if err := writeMySQLPacket(conn, sequence, []byte{0xfe, 0, 0, 2, 0}); err != nil {
		return err
	}
	sequence++
	for index, row := range reply.rows {
		if reply.blocked != nil && index == reply.blockAt {
			close(reply.blocked)
			<-stop
		}
		payload := []byte{}
		for _, value := range row {
			if value.null {
				payload = append(payload, 0xfb)
			} else {
				payload = appendLenencString(payload, value.text)
			}
		}
		if err := writeMySQLPacket(conn, sequence, payload); err != nil {
			return err
		}
		sequence++
	}
	return writeMySQLPacket(conn, sequence, []byte{0xfe, 0, 0, 2, 0})
}

func appendLenencString(dst []byte, value string) []byte {
	dst = appendLenencInt(dst, uint64(len(value)))
	return append(dst, value...)
}

func appendLenencInt(dst []byte, value uint64) []byte {
	switch {
	case value < 251:
		return append(dst, byte(value))
	case value < 1<<16:
		return binary.LittleEndian.AppendUint16(append(dst, 0xfc), uint16(value))
	case value < 1<<24:
		return append(dst, 0xfd, byte(value), byte(value>>8), byte(value>>16))
	default:
		return binary.LittleEndian.AppendUint64(append(dst, 0xfe), value)
	}
}

func writeMySQLPacket(conn net.Conn, sequence byte, payload []byte) error {
	header := []byte{byte(len(payload)), byte(len(payload) >> 8), byte(len(payload) >> 16), sequence}
	if _, err := conn.Write(append(header, payload...)); err != nil {
		return err
	}
	return nil
}

func readMySQLPacket(conn net.Conn, sequence byte) ([]byte, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(conn, header); err != nil {
		return nil, err
	}
	length := int(header[0]) | int(header[1])<<8 | int(header[2])<<16
	if length > 1<<24 {
		return nil, fmt.Errorf("MySQL packet too large: %d", length)
	}
	if header[3] != sequence {
		return nil, fmt.Errorf("MySQL packet sequence = %d; want %d", header[3], sequence)
	}
	payload := make([]byte, length)
	_, err := io.ReadFull(conn, payload)
	return payload, err
}

func mysqlBulk(value string) fakeMySQLValue {
	return fakeMySQLValue{text: value}
}

func mysqlNull() fakeMySQLValue {
	return fakeMySQLValue{null: true}
}

func mysqlInteger(value int) string {
	return strconv.Itoa(value)
}
