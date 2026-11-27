package dbclient

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

const (
	maxRedisRows         = 1000
	maxRedisReplyNodes   = 10000
	maxRedisReplyBytes   = 8 << 20
	maxRedisValueBytes   = 1 << 20
	maxRedisHeaderBytes  = 64 << 10
	maxRedisReplyDepth   = 1000
	redisTruncatedMarker = "..."
)

type redisReplyError string

func (e redisReplyError) Error() string { return string(e) }

type redisReplyValue struct {
	kind      byte
	scalar    any
	array     []*redisReplyValue
	object    []redisReplyEntry
	truncated bool
}

type redisReplyEntry struct {
	key   *redisReplyValue
	value *redisReplyValue
}

type redisReplyFrame struct {
	value     *redisReplyValue
	remaining int
	object    bool
	attribute bool
	discard   bool
	key       *redisReplyValue
}

type redisBulkRead struct {
	kind       byte
	value      *redisReplyValue
	remaining  int
	terminator int
	store      bool
	text       strings.Builder
	prefix     [4]byte
	prefixLen  int
}

// redisReplyParser consumes the raw RESP stream written by go-redis. The
// go-redis raw writer parses frame boundaries without constructing arrays or
// bulk strings, while this parser retains only a bounded result.
type redisReplyParser struct {
	stack          []redisReplyFrame
	root           *redisReplyValue
	line           []byte
	bulk           *redisBulkRead
	nodes          int
	bytes          int
	truncated      bool
	valueTruncated bool
}

func newRedisReplyParser() *redisReplyParser {
	return &redisReplyParser{}
}

func (p *redisReplyParser) Write(data []byte) (int, error) {
	written := len(data)
	for len(data) > 0 {
		if p.bulk != nil {
			n := min(len(data), p.bulk.remaining)
			if n > 0 {
				chunk := data[:n]
				if p.bulk.kind == '=' && p.bulk.prefixLen < len(p.bulk.prefix) {
					prefixBytes := min(len(p.bulk.prefix)-p.bulk.prefixLen, len(chunk))
					copy(p.bulk.prefix[p.bulk.prefixLen:], chunk[:prefixBytes])
					p.bulk.prefixLen += prefixBytes
					chunk = chunk[prefixBytes:]
					if p.bulk.prefixLen == len(p.bulk.prefix) && p.bulk.prefix[3] != ':' {
						return written - len(data) + prefixBytes, errors.New("dbclient: invalid Redis verbatim string")
					}
				}
				if p.bulk.store {
					allowed := min(len(chunk), maxRedisValueBytes-p.bulk.text.Len())
					allowed = min(allowed, maxRedisReplyBytes-p.bytes)
					if allowed > 0 {
						_, _ = p.bulk.text.Write(chunk[:allowed])
						p.bytes += allowed
					}
					if allowed < len(chunk) {
						p.bulk.value.truncated = true
						p.truncated = true
						p.valueTruncated = true
					}
				}
				p.bulk.remaining -= n
				data = data[n:]
				continue
			}
			if p.bulk.terminator < 2 {
				if data[0] != "\r\n"[p.bulk.terminator] {
					return written - len(data), errors.New("dbclient: invalid Redis bulk terminator")
				}
				p.bulk.terminator++
				data = data[1:]
				if p.bulk.terminator == 2 {
					if err := p.finishBulk(); err != nil {
						return written - len(data), err
					}
				}
				continue
			}
			if err := p.finishBulk(); err != nil {
				return written - len(data), err
			}
			continue
		}

		newline := bytes.IndexByte(data, '\n')
		if newline < 0 {
			if len(p.line)+len(data) > maxRedisHeaderBytes {
				return written - len(data), errors.New("dbclient: Redis reply header too large")
			}
			p.line = append(p.line, data...)
			break
		}
		if len(p.line)+newline > maxRedisHeaderBytes {
			return written - len(data), errors.New("dbclient: Redis reply header too large")
		}
		p.line = append(p.line, data[:newline]...)
		data = data[newline+1:]
		if len(p.line) > 0 && p.line[len(p.line)-1] == '\r' {
			p.line = p.line[:len(p.line)-1]
		}
		if err := p.readLine(); err != nil {
			return written - len(data), err
		}
		p.line = p.line[:0]
	}
	return written, nil
}

func (p *redisReplyParser) readLine() error {
	if len(p.line) == 0 {
		return errors.New("dbclient: empty Redis reply")
	}
	kind := p.line[0]
	payload := p.line[1:]
	switch kind {
	case '|':
		count, err := redisReplyCount(kind, payload)
		if err != nil {
			return err
		}
		if count < 0 {
			return errors.New("dbclient: invalid Redis attribute count")
		}
		if count > math.MaxInt/2 {
			return errors.New("dbclient: Redis attribute count too large")
		}
		if count > 0 {
			if err := p.pushFrame(nil, count*2, false, true, true); err != nil {
				return err
			}
		}
		return nil
	case '*', '~', '>', '%':
		count, err := redisReplyCount(kind, payload)
		if err != nil {
			return err
		}
		if count < 0 {
			return p.accept(&redisReplyValue{kind: '_', scalar: nil})
		}
		store := p.canStore()
		value := p.newValue(kind, store)
		if count > maxRedisRows {
			value.truncated = true
			p.truncated = true
		}
		capacity := min(count, maxRedisRows)
		if store {
			if kind == '%' {
				value.object = make([]redisReplyEntry, 0, capacity)
			} else {
				value.array = make([]*redisReplyValue, 0, capacity)
			}
		}
		if err := p.accept(value); err != nil {
			return err
		}
		remaining := count
		if kind == '%' {
			if count > math.MaxInt/2 {
				return errors.New("dbclient: Redis map count too large")
			}
			remaining *= 2
		}
		if remaining > 0 {
			return p.pushFrame(value, remaining, kind == '%', false, !store)
		}
		return nil
	case '$', '=', '!':
		length, err := redisReplyCount(kind, payload)
		if err != nil {
			return err
		}
		if length < 0 {
			return p.accept(&redisReplyValue{kind: '_', scalar: nil})
		}
		store := p.canStore()
		value := p.newValue(kind, store)
		p.bulk = &redisBulkRead{kind: kind, value: value, remaining: length, store: store}
		return nil
	case '+':
		return p.acceptScalar('+', string(payload))
	case ':':
		value, err := strconv.ParseInt(string(payload), 10, 64)
		if err != nil {
			return fmt.Errorf("dbclient: invalid Redis integer: %w", err)
		}
		return p.acceptScalar(':', value)
	case ',':
		value, err := strconv.ParseFloat(string(payload), 64)
		if err != nil {
			return fmt.Errorf("dbclient: invalid Redis float: %w", err)
		}
		return p.acceptScalar(',', value)
	case '#':
		switch string(payload) {
		case "t":
			return p.acceptScalar('#', true)
		case "f":
			return p.acceptScalar('#', false)
		default:
			return errors.New("dbclient: invalid Redis boolean")
		}
	case '(':
		value, ok := new(big.Int).SetString(string(payload), 10)
		if !ok {
			return errors.New("dbclient: invalid Redis big integer")
		}
		return p.acceptScalar('(', value)
	case '_':
		return p.acceptScalar('_', nil)
	case '-':
		return p.acceptScalar('-', redisReplyError(string(payload)))
	default:
		return fmt.Errorf("dbclient: unsupported Redis reply type %q", kind)
	}
}

func redisReplyCount(kind byte, payload []byte) (int, error) {
	count, err := strconv.Atoi(string(payload))
	if err != nil {
		return 0, fmt.Errorf("dbclient: invalid Redis reply length: %w", err)
	}
	if count < -1 {
		return 0, fmt.Errorf("dbclient: invalid Redis reply length %d", count)
	}
	if count == -1 && kind != '$' && kind != '=' && kind != '!' && kind != '*' && kind != '~' && kind != '>' && kind != '%' {
		return 0, fmt.Errorf("dbclient: invalid Redis nil reply %q", kind)
	}
	return count, nil
}

func (p *redisReplyParser) canStore() bool {
	if len(p.stack) > 0 {
		frame := &p.stack[len(p.stack)-1]
		if frame.discard || frame.attribute {
			return false
		}
		if !frame.object && len(frame.value.array) >= maxRedisRows {
			p.truncated = true
			return false
		}
		if frame.object && len(frame.value.object) >= maxRedisRows {
			p.truncated = true
			return false
		}
	}
	if p.nodes >= maxRedisReplyNodes {
		p.truncated = true
		return false
	}
	return true
}

func (p *redisReplyParser) newValue(kind byte, store bool) *redisReplyValue {
	if !store {
		return &redisReplyValue{kind: kind, truncated: true}
	}
	p.nodes++
	return &redisReplyValue{kind: kind}
}

func (p *redisReplyParser) pushFrame(value *redisReplyValue, remaining int, object, attribute, discard bool) error {
	if len(p.stack) >= maxRedisReplyDepth {
		return errors.New("dbclient: maximum Redis reply nesting exceeded")
	}
	p.stack = append(p.stack, redisReplyFrame{
		value:     value,
		remaining: remaining,
		object:    object,
		attribute: attribute,
		discard:   discard,
	})
	return nil
}

func (p *redisReplyParser) acceptScalar(kind byte, scalar any) error {
	store := p.canStore()
	value := p.newValue(kind, store)
	if store {
		value.scalar = scalar
		if text, ok := scalar.(string); ok {
			allowed := min(len(text), maxRedisReplyBytes-p.bytes)
			if allowed < len(text) {
				value.scalar = text[:allowed] + redisTruncatedMarker
				value.truncated = true
				p.truncated = true
				p.valueTruncated = true
			}
			p.bytes += allowed
		}
	}
	return p.accept(value)
}

func (p *redisReplyParser) accept(value *redisReplyValue) error {
	if len(p.stack) == 0 {
		if p.root != nil {
			return errors.New("dbclient: multiple Redis root replies")
		}
		p.root = value
		return nil
	}
	frame := &p.stack[len(p.stack)-1]
	if !frame.discard {
		if frame.object {
			if len(frame.value.object) >= maxRedisRows {
				frame.key = nil
			} else if frame.key == nil {
				switch value.kind {
				case '*', '~', '>', '%':
					return errors.New("dbclient: Redis map key must be scalar")
				}
				frame.key = value
			} else {
				frame.value.object = append(frame.value.object, redisReplyEntry{key: frame.key, value: value})
				frame.key = nil
			}
		} else if len(frame.value.array) < maxRedisRows {
			frame.value.array = append(frame.value.array, value)
		}
	}
	frame.remaining--
	if frame.remaining == 0 {
		p.stack = p.stack[:len(p.stack)-1]
	}
	return nil
}

func (p *redisReplyParser) finishBulk() error {
	bulk := p.bulk
	p.bulk = nil
	if bulk.kind == '=' && (bulk.prefixLen != len(bulk.prefix) || bulk.prefix[3] != ':') {
		return errors.New("dbclient: invalid Redis verbatim string")
	}
	if !bulk.store {
		return p.accept(bulk.value)
	}
	text := bulk.text.String()
	if bulk.value.truncated {
		text += redisTruncatedMarker
	}
	if bulk.kind == '!' {
		bulk.value.scalar = redisReplyError(text)
	} else {
		bulk.value.scalar = text
	}
	return p.accept(bulk.value)
}

func (p *redisReplyParser) result() (*redisReplyValue, bool, error) {
	if p.root == nil || p.bulk != nil || len(p.stack) != 0 || len(p.line) != 0 {
		return nil, false, errors.New("dbclient: incomplete Redis reply")
	}
	return p.root, p.truncated, nil
}

func formatRedisReply(value *redisReplyValue) Result {
	if value == nil {
		return Result{Columns: []string{"Value"}, Rows: [][]string{{"NULL"}}}
	}
	switch value.kind {
	case '*', '~', '>':
		result := Result{Columns: []string{"Value"}, Rows: make([][]string, 0, min(len(value.array), maxRedisRows))}
		for i, item := range value.array {
			if i == maxRedisRows {
				result.Truncated = true
				break
			}
			result.Rows = append(result.Rows, []string{formatRedisReplyCell(item)})
			markRedisNestedCell(&result, i, 0, item)
		}
		result.Truncated = result.Truncated || value.truncated
		return result
	case '%':
		entries := append([]redisReplyEntry(nil), value.object...)
		sort.Slice(entries, func(i, j int) bool {
			return formatRedisReplyKey(entries[i].key) < formatRedisReplyKey(entries[j].key)
		})
		result := Result{Columns: []string{"Field", "Value"}, Rows: make([][]string, 0, min(len(entries), maxRedisRows))}
		for i, entry := range entries {
			if i == maxRedisRows {
				result.Truncated = true
				break
			}
			result.Rows = append(result.Rows, []string{formatRedisReplyKey(entry.key), formatRedisReplyCell(entry.value)})
			markRedisNestedCell(&result, i, 1, entry.value)
		}
		result.Truncated = result.Truncated || value.truncated
		return result
	default:
		return Result{Columns: []string{"Value"}, Rows: [][]string{{formatRedisReplyCell(value)}}, Truncated: value.truncated}
	}
}

func formatRedisScan(value *redisReplyValue) Result {
	result := Result{Columns: []string{"Cursor", "Key"}}
	if value == nil || value.kind != '*' || len(value.array) == 0 {
		return formatRedisReply(value)
	}
	result.Cursor = formatRedisReplyKey(value.array[0])
	result.Truncated = value.truncated
	keys := value.array[1:]
	if len(value.array) == 2 && (value.array[1].kind == '*' || value.array[1].kind == '~' || value.array[1].kind == '>') {
		keys = value.array[1].array
		result.Truncated = result.Truncated || value.array[1].truncated
	}
	for index, item := range keys {
		if index == maxRedisRows {
			result.Truncated = true
			break
		}
		result.Rows = append(result.Rows, []string{result.Cursor, formatRedisReplyKey(item)})
		markRedisNestedCell(&result, index, 1, item)
	}
	return result
}

func markRedisNestedCell(result *Result, row, column int, value *redisReplyValue) {
	if value == nil {
		return
	}
	switch value.kind {
	case '*', '~', '>', '%':
		if result.NestedCells == nil {
			result.NestedCells = make(map[[2]int]bool)
		}
		result.NestedCells[[2]int{row, column}] = true
	}
}

func formatRedisReplyKey(value *redisReplyValue) string {
	if value == nil {
		return "NULL"
	}
	return formatRedisScalar(value.scalar)
}

func formatRedisReplyCell(value *redisReplyValue) string {
	if value == nil {
		return "NULL"
	}
	switch value.kind {
	case '*', '~', '>', '%':
		return formatRedisReplyNested(value)
	default:
		return formatRedisScalar(value.scalar)
	}
}

func formatRedisReplyNested(value *redisReplyValue) string {
	var result strings.Builder
	switch value.kind {
	case '*', '~', '>':
		result.WriteByte('[')
		for i, item := range value.array {
			if i > 0 {
				result.WriteString(", ")
			}
			result.WriteString(formatRedisReplyNested(item))
		}
		if value.truncated {
			if len(value.array) > 0 {
				result.WriteString(", ")
			}
			result.WriteString(redisTruncatedMarker)
		}
		result.WriteByte(']')
	case '%':
		entries := append([]redisReplyEntry(nil), value.object...)
		sort.Slice(entries, func(i, j int) bool {
			return formatRedisReplyKey(entries[i].key) < formatRedisReplyKey(entries[j].key)
		})
		result.WriteByte('{')
		for i, entry := range entries {
			if i > 0 {
				result.WriteString(", ")
			}
			result.WriteString(strconv.Quote(formatRedisReplyKey(entry.key)))
			result.WriteString(": ")
			result.WriteString(formatRedisReplyNested(entry.value))
		}
		if value.truncated {
			if len(entries) > 0 {
				result.WriteString(", ")
			}
			result.WriteString(redisTruncatedMarker)
		}
		result.WriteByte('}')
	default:
		result.WriteString(formatRedisReplyNestedScalar(value.scalar))
	}
	return result.String()
}

func formatRedisReplyNestedScalar(value any) string {
	switch value := value.(type) {
	case string:
		return strconv.Quote(value)
	case []byte:
		return strconv.Quote(string(value))
	default:
		return formatRedisScalar(value)
	}
}
