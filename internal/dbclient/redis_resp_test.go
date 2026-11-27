package dbclient

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestRedisReplyParserArray(t *testing.T) {
	t.Parallel()
	parser := newRedisReplyParser()
	reply := redisArray("one", "two", "three")
	for i := 0; i < len(reply); i++ {
		if _, err := parser.Write([]byte{reply[i]}); err != nil {
			t.Fatalf("Write byte %d: %v", i, err)
		}
	}
	value, truncated, err := parser.result()
	if err != nil {
		t.Fatalf("result: %v (root=%#v stack=%#v line=%q bulk=%#v)", err, parser.root, parser.stack, parser.line, parser.bulk)
	}
	if truncated {
		t.Fatal("small reply was truncated")
	}
	result := formatRedisReply(value)
	if len(result.Rows) != 3 || result.Rows[0][0] != "one" || result.Rows[2][0] != "three" {
		t.Fatalf("result = %#v", result)
	}
}

func TestRedisReplyParserNestedChunks(t *testing.T) {
	t.Parallel()
	parser := newRedisReplyParser()
	reply := "*2\r\n$5\r\nhello\r\n*2\r\n$1\r\nx\r\n:2\r\n"
	for len(reply) > 0 {
		n := min(len(reply), 3)
		if _, err := parser.Write([]byte(reply[:n])); err != nil {
			t.Fatalf("Write: %v", err)
		}
		reply = reply[n:]
	}
	value, _, err := parser.result()
	if err != nil {
		t.Fatalf("result: %v", err)
	}
	if got := formatRedisReply(value).Rows[1][0]; got != `["x", 2]` {
		t.Fatalf("nested row = %q", got)
	}
}

func TestRedisReplyParserSimpleString(t *testing.T) {
	t.Parallel()
	parser := newRedisReplyParser()
	if _, err := parser.Write([]byte("+OK\r\n")); err != nil {
		t.Fatal(err)
	}
	value, _, err := parser.result()
	if err != nil {
		t.Fatal(err)
	}
	if got := formatRedisReply(value).Rows[0][0]; got != "OK" {
		t.Fatalf("row = %q", got)
	}
}

func TestRedisReplyParserAttributes(t *testing.T) {
	t.Parallel()
	parser := newRedisReplyParser()
	reply := "|1\r\n+key\r\n+value\r\n$5\r\nhello\r\n"
	if _, err := parser.Write([]byte(reply)); err != nil {
		t.Fatal(err)
	}
	value, truncated, err := parser.result()
	if err != nil {
		t.Fatal(err)
	}
	if truncated || formatRedisReply(value).Rows[0][0] != "hello" {
		t.Fatalf("value = %#v, truncated = %v", value, truncated)
	}
}

func TestRedisReplyParserTruncatesArray(t *testing.T) {
	t.Parallel()
	parser := newRedisReplyParser()
	var reply strings.Builder
	reply.WriteString("*1001\r\n")
	for i := 0; i < 1001; i++ {
		reply.WriteString(":1\r\n")
	}
	if _, err := parser.Write([]byte(reply.String())); err != nil {
		t.Fatal(err)
	}
	value, truncated, err := parser.result()
	if err != nil {
		t.Fatal(err)
	}
	result := formatRedisReply(value)
	if !truncated || !result.Truncated || len(result.Rows) != maxRedisRows {
		t.Fatalf("rows = %d, parser truncated = %v, result = %#v", len(result.Rows), truncated, result.Truncated)
	}
	if parser.nodes > maxRedisReplyNodes {
		t.Fatalf("parser retained %d nodes; limit is %d", parser.nodes, maxRedisReplyNodes)
	}
}

func TestRedisReplyParserTruncatesMap(t *testing.T) {
	t.Parallel()
	parser := newRedisReplyParser()
	var reply strings.Builder
	reply.WriteString("%1001\r\n")
	for i := 0; i < 1001; i++ {
		reply.WriteString("+key\r\n:1\r\n")
	}
	if _, err := parser.Write([]byte(reply.String())); err != nil {
		t.Fatal(err)
	}
	value, truncated, err := parser.result()
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(value.object) != maxRedisRows || parser.nodes != 2*maxRedisRows+1 {
		t.Fatalf("map entries=%d nodes=%d truncated=%v; want bounded map", len(value.object), parser.nodes, truncated)
	}
	result := formatRedisReply(value)
	if len(result.Rows) != maxRedisRows || !result.Truncated {
		t.Fatalf("map result rows=%d truncated=%v", len(result.Rows), result.Truncated)
	}
}

func TestRedisReplyParserRESP3MapAndScalars(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		reply string
		want  Result
	}{
		{
			name:  "map",
			reply: "%3\r\n$1\r\nb\r\n:2\r\n$1\r\na\r\n$5\r\nhello\r\n$1\r\nc\r\n_\r\n",
			want:  Result{Columns: []string{"Field", "Value"}, Rows: [][]string{{"a", "hello"}, {"b", "2"}, {"c", "NULL"}}},
		},
		{name: "set", reply: "~2\r\n$1\r\na\r\n$1\r\nb\r\n", want: Result{Columns: []string{"Value"}, Rows: [][]string{{"a"}, {"b"}}}},
		{name: "nested array", reply: "*1\r\n*2\r\n$1\r\na\r\n:1\r\n", want: Result{Columns: []string{"Value"}, Rows: [][]string{{`["a", 1]`}}, NestedCells: map[[2]int]bool{{0, 0}: true}}},
		{name: "literal JSON string", reply: "*1\r\n$13\r\n[\"x\",\"y\",\"z\"]\r\n", want: Result{Columns: []string{"Value"}, Rows: [][]string{{`["x","y","z"]`}}}},
		{name: "verbatim", reply: "=9\r\ntxt:hello\r\n", want: Result{Columns: []string{"Value"}, Rows: [][]string{{"hello"}}}},
		{name: "bigint", reply: "(123456789012345678901234567890\r\n", want: Result{Columns: []string{"Value"}, Rows: [][]string{{"123456789012345678901234567890"}}}},
		{name: "bool", reply: "#t\r\n", want: Result{Columns: []string{"Value"}, Rows: [][]string{{"true"}}}},
		{name: "null", reply: "_\r\n", want: Result{Columns: []string{"Value"}, Rows: [][]string{{"NULL"}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			parser := newRedisReplyParser()
			if _, err := parser.Write([]byte(test.reply)); err != nil {
				t.Fatal(err)
			}
			value, truncated, err := parser.result()
			if err != nil {
				t.Fatal(err)
			}
			result := formatRedisReply(value)
			result.Truncated = result.Truncated || truncated
			if !reflect.DeepEqual(result, test.want) {
				t.Fatalf("result = %#v; want %#v", result, test.want)
			}
		})
	}
}

func TestRedisReplyParserBoundsBulkString(t *testing.T) {
	t.Parallel()
	parser := newRedisReplyParser()
	value := strings.Repeat("x", maxRedisValueBytes+1)
	reply := "$" + strconv.Itoa(len(value)) + "\r\n" + value + "\r\n"
	if _, err := parser.Write([]byte(reply)); err != nil {
		t.Fatal(err)
	}
	root, truncated, err := parser.result()
	if err != nil {
		t.Fatal(err)
	}
	result := formatRedisReply(root)
	if !truncated || !parser.valueTruncated || !result.Truncated {
		t.Fatalf("oversized bulk string was not marked truncated: parser=%v value=%v result=%v bytes=%d", truncated, parser.valueTruncated, result.Truncated, parser.bytes)
	}
	if len(result.Rows[0][0]) != maxRedisValueBytes+len(redisTruncatedMarker) {
		t.Fatalf("bounded string length = %d", len(result.Rows[0][0]))
	}
}

func TestRedisReplyParserVerbatimPrefixSurvivesExhaustedByteBudget(t *testing.T) {
	t.Parallel()
	parser := newRedisReplyParser()
	if _, err := parser.Write([]byte("=9\r\n")); err != nil {
		t.Fatal(err)
	}
	parser.bytes = maxRedisReplyBytes
	if _, err := parser.Write([]byte("t")); err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Write([]byte("xt:hello\r\n")); err != nil {
		t.Fatalf("valid verbatim prefix was rejected after budget exhaustion: %v", err)
	}
	value, truncated, err := parser.result()
	if err != nil {
		t.Fatal(err)
	}
	result := formatRedisReply(value)
	if !truncated || !parser.valueTruncated || !result.Truncated {
		t.Fatalf("verbatim reply was not marked truncated: parser=%v value=%v result=%v", truncated, parser.valueTruncated, result.Truncated)
	}
	if got := result.Rows[0][0]; got != redisTruncatedMarker {
		t.Fatalf("bounded verbatim value = %q; want %q", got, redisTruncatedMarker)
	}
}

func TestRedisReplyParserRejectsMalformedInput(t *testing.T) {
	t.Parallel()
	replies := []string{"$3\r\nab", "+OK\r\n+PONG\r\n", "%1\r\n*0\r\n:1\r\n", "=3\r\ntxt\r\n", "=4\r\nxt:!\r\n", "|1\r\n+key\r\n=4\r\nxt:!\r\n"}
	var truncated strings.Builder
	truncated.WriteString("*" + strconv.Itoa(maxRedisRows+1) + "\r\n")
	for range maxRedisRows {
		truncated.WriteString(":1\r\n")
	}
	truncated.WriteString("=4\r\nxt:!\r\n")
	replies = append(replies, truncated.String())
	for _, reply := range replies {
		parser := newRedisReplyParser()
		var err error
		for index := 0; index < len(reply); index++ {
			if _, err = parser.Write([]byte{reply[index]}); err != nil {
				break
			}
		}
		if err == nil {
			_, _, err = parser.result()
		}
		if err == nil {
			t.Errorf("malformed reply %q was accepted", reply)
		}
	}
}

func TestFormatRedisResultDefensiveLimit(t *testing.T) {
	t.Parallel()
	values := make([]any, maxRedisRows+1)
	for i := range values {
		values[i] = i
	}
	result := formatRedisResult(values)
	if len(result.Rows) != maxRedisRows || !result.Truncated {
		t.Fatalf("defensive limit returned %d rows, truncated=%v", len(result.Rows), result.Truncated)
	}
}

func TestFormatRedisScanKeepsCursorAndBoundsKeys(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		reply string
	}{
		{name: "RESP2", reply: "*3\r\n$2\r\n42\r\n$3\r\none\r\n$3\r\ntwo\r\n"},
		{name: "RESP3", reply: "*2\r\n$2\r\n42\r\n*2\r\n$3\r\none\r\n$3\r\ntwo\r\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			parser := newRedisReplyParser()
			if _, err := parser.Write([]byte(test.reply)); err != nil {
				t.Fatal(err)
			}
			value, truncated, err := parser.result()
			if err != nil {
				t.Fatal(err)
			}
			result := formatRedisScan(value)
			want := Result{Columns: []string{"Cursor", "Key"}, Cursor: "42", Rows: [][]string{{"42", "one"}, {"42", "two"}}}
			if truncated || !reflect.DeepEqual(result, want) {
				t.Fatalf("scan = %#v, want %#v", result, want)
			}
		})
	}

	parser := newRedisReplyParser()
	var reply strings.Builder
	reply.WriteString("*1002\r\n$1\r\n0\r\n")
	for i := 0; i < 1001; i++ {
		reply.WriteString("$1\r\nx\r\n")
	}
	if _, err := parser.Write([]byte(reply.String())); err != nil {
		t.Fatal(err)
	}
	value, truncated, err := parser.result()
	if err != nil {
		t.Fatal(err)
	}
	result := formatRedisScan(value)
	result.Truncated = result.Truncated || truncated
	if result.Cursor != "0" || len(result.Rows) != maxRedisRows-1 || !result.Truncated {
		t.Fatalf("bounded scan cursor=%q rows=%d truncated=%v", result.Cursor, len(result.Rows), result.Truncated)
	}

	parser = newRedisReplyParser()
	reply.Reset()
	reply.WriteString("*2\r\n$1\r\n0\r\n*1001\r\n")
	for i := 0; i < 1001; i++ {
		reply.WriteString("$1\r\nx\r\n")
	}
	if _, err := parser.Write([]byte(reply.String())); err != nil {
		t.Fatal(err)
	}
	value, truncated, err = parser.result()
	if err != nil {
		t.Fatal(err)
	}
	result = formatRedisScan(value)
	result.Truncated = result.Truncated || truncated
	if result.Cursor != "0" || len(result.Rows) != maxRedisRows || !result.Truncated {
		t.Fatalf("bounded RESP3 scan cursor=%q rows=%d truncated=%v", result.Cursor, len(result.Rows), result.Truncated)
	}
}
