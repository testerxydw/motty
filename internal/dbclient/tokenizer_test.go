package dbclient

import (
	"reflect"
	"testing"
)

func TestTokenize(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr bool
	}{
		{name: "empty"},
		{name: "whitespace", input: " \t\r\n"},
		{name: "plain", input: "PING", want: []string{"PING"}},
		{name: "arguments", input: "  SET\tkey\r\nvalue  ", want: []string{"SET", "key", "value"}},
		{name: "single quotes", input: `SET 'key with spaces' 'it\'s fine'`, want: []string{"SET", "key with spaces", "it's fine"}},
		{name: "double quotes", input: `SET "key with spaces" "say \"hi\""`, want: []string{"SET", "key with spaces", `say "hi"`}},
		{name: "unquoted escapes", input: `SET key\ name value\\path`, want: []string{"SET", "key name", `value\path`}},
		{name: "escaped quotes", input: `SET a\"b c\'d`, want: []string{"SET", `a"b`, "c'd"}},
		{name: "adjacent quotes", input: `pre"fix mid"' and more'`, want: []string{"prefix mid and more"}},
		{name: "empty quoted arguments", input: `SET "" '' tail`, want: []string{"SET", "", "", "tail"}},
		{name: "double quoted escapes", input: `SET "a\nb" "\x41\a\b\r\t"`, want: []string{"SET", "a\nb", "A\a\b\r\t"}},
		{name: "single quoted backslashes are literal", input: `SET 'a\nb' 'a\\b'`, want: []string{"SET", `a\nb`, `a\\b`}},
		{name: "hex escaped nul", input: `SET key "\x00\xff"`, want: []string{"SET", "key", string([]byte{0, 0xff})}},
		{name: "unicode whitespace", input: "SET\u2003\"键 名\" \"值\"", want: []string{"SET", "键 名", "值"}},
		{name: "hash is literal", input: "SET key #value", want: []string{"SET", "key", "#value"}},
		{name: "open single quote", input: `SET 'open`, wantErr: true},
		{name: "open double quote", input: `SET "open`, wantErr: true},
		{name: "trailing escape", input: `SET key\`, wantErr: true},
		{name: "quoted trailing escape", input: `SET 'open\`, wantErr: true},
		{name: "short hex escape", input: `SET key "\x4"`, wantErr: true},
		{name: "invalid hex escape", input: `SET key "\xzz"`, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := tokenize(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatalf("tokenize(%q) returned no error", test.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("tokenize(%q): %v", test.input, err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("tokenize(%q) = %#v; want %#v", test.input, got, test.want)
			}
		})
	}
}
