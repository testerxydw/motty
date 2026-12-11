package dbclient

import (
	"strings"
	"testing"
)

func TestParseRedisClientList(t *testing.T) {
	result, err := ParseRedisClientList(Result{Rows: [][]string{{"id=7 addr=127.0.0.1:5000 name= age=12 idle=0 db=0 cmd=client|list\nid=8 addr=127.0.0.1:5001 future=yes cmd=get"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 2 || result.Truncated {
		t.Fatalf("parsed result = %+v", result)
	}
	index := map[string]int{}
	for column, name := range result.Columns {
		index[name] = column
	}
	if got := result.Rows[0][index["id"]]; got != "7" {
		t.Fatalf("id = %q", got)
	}
	if got := result.Rows[0][index["cmd"]]; got != "client|list" {
		t.Fatalf("cmd = %q", got)
	}
	if result.Columns[len(result.Columns)-1] != "future" || result.Rows[1][index["future"]] != "yes" {
		t.Fatalf("future field was not preserved: %+v", result)
	}
}

func TestParseRedisClientListEmptyAndMalformed(t *testing.T) {
	for _, result := range []Result{{}, {Rows: [][]string{{"\n\r"}}}} {
		parsed, err := ParseRedisClientList(result)
		if err != nil || len(parsed.Rows) != 0 || parsed.Truncated {
			t.Fatalf("empty CLIENT LIST = %+v, %v", parsed, err)
		}
	}
	if _, err := ParseRedisClientList(Result{Rows: [][]string{{"id=7\nbroken record"}}}); err == nil {
		t.Fatal("malformed CLIENT LIST was accepted")
	}
}

func TestParseRedisClientListBoundsRows(t *testing.T) {
	var text strings.Builder
	for index := 0; index < maxRedisRows+1; index++ {
		text.WriteString("id=1 cmd=get\n")
	}
	result, err := ParseRedisClientList(Result{Rows: [][]string{{text.String()}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != maxRedisRows || !result.Truncated {
		t.Fatalf("rows=%d truncated=%v", len(result.Rows), result.Truncated)
	}
}
