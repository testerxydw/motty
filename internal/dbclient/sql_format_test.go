package dbclient

import (
	"errors"
	"strings"
	"testing"
)

func TestFormatMySQLSQL(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{
			name: "select clauses",
			sql:  "select id,name from users where id=1 and name='a';",
			want: "SELECT\n  id,\n  name\nFROM users\nWHERE\n  id = 1\n  AND name = 'a';",
		},
		{
			name: "delete from",
			sql:  "delete from users where id=1",
			want: "DELETE FROM users\nWHERE\n  id = 1",
		},
		{
			name: "join",
			sql:  "select u.id from users u left join orders o on u.id=o.user_id where o.id>2",
			want: "SELECT\n  u.id\nFROM users u\nLEFT JOIN orders o\n  ON u.id = o.user_id\nWHERE\n  o.id > 2",
		},
		{
			name: "union",
			sql:  "select id from a union all select id from b",
			want: "SELECT\n  id\nFROM a\nUNION ALL\nSELECT\n  id\nFROM b",
		},
		{
			name: "functions and json operators",
			sql:  "select coalesce(name,'x'),json_extract(payload,'$.a->>b') from t",
			want: "SELECT\n  COALESCE(name, 'x'),\n  JSON_EXTRACT(payload, '$.a->>b')\nFROM t",
		},
		{
			name: "preserve quoted text and comments",
			sql:  "select $delete$ as body,'FROM x' as s,`select` from t # keep FROM\nwhere id=1",
			want: "SELECT\n  $delete$ AS body,\n  'FROM x' AS s,\n  `select`\nFROM t # keep FROM\nWHERE\n  id = 1",
		},
		{
			name: "dollar identifiers",
			sql:  "select $a$,$$ from t where id=1",
			want: "SELECT\n  $a$,\n  $$\nFROM t\nWHERE\n  id = 1",
		},
		{
			name: "multi character operators",
			sql:  "select a<=>b,c->>'$.x',d::int from t",
			want: "SELECT\n  a <=> b,\n  c ->> '$.x',\n  d :: int\nFROM t",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := FormatMySQLSQL(test.sql)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("formatted SQL mismatch\nwant:\n%s\n\ngot:\n%s", test.want, got)
			}
		})
	}
}

func TestFormatMySQLSQLRejectsUnclosedConstructs(t *testing.T) {
	for _, sql := range []string{"SELECT 'x", "SELECT `x", "SELECT 1 /* x", "SELECT 1 -- x\nFROM 'y"} {
		if _, err := FormatMySQLSQL(sql); !errors.Is(err, ErrInvalidMySQLStatement) {
			t.Errorf("FormatMySQLSQL(%q) error = %v", sql, err)
		}
	}
}

func TestFormatMySQLSQLWhitespaceOnly(t *testing.T) {
	got, err := FormatMySQLSQL(" \n\t")
	if err != nil || got != "" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestFormatMySQLSQLDoesNotTreatArithmeticAsComment(t *testing.T) {
	got, err := FormatMySQLSQL("SELECT 2--1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "2 - - 1") {
		t.Fatalf("arithmetic was changed incorrectly: %q", got)
	}
}
