package dbclient

import (
	"errors"
	"reflect"
	"testing"
)

func TestSplitMySQLStatements(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{name: "empty", sql: " ; -- only\n/* comment */ ; # tail"},
		{name: "outer delimiters", sql: "SELECT 1; SELECT 2;\n", want: []string{"SELECT 1", "SELECT 2"}},
		{name: "quoted delimiters", sql: "SELECT ';', \"a;\", `b;c`; SELECT 2", want: []string{"SELECT ';', \"a;\", `b;c`", "SELECT 2"}},
		{name: "escapes and doubled quotes", sql: `SELECT 'it\'s;fine', "a"";b", ` + "`c``;d`" + `;`, want: []string{`SELECT 'it\'s;fine', "a"";b", ` + "`c``;d`"}},
		{name: "comments", sql: "SELECT 1 /* ; */; -- ;\n# ;\nSELECT 2 -- ;", want: []string{"SELECT 1 /* ; */", "-- ;\n# ;\nSELECT 2 -- ;"}},
		{name: "arithmetic minus", sql: "SELECT 2--1; SELECT 3- -1", want: []string{"SELECT 2--1", "SELECT 3- -1"}},
		{name: "dollar identifiers", sql: "SELECT $a$ FROM t; DELETE FROM u WHERE id = $a$", want: []string{"SELECT $a$ FROM t", "DELETE FROM u WHERE id = $a$"}},
		{name: "dollar punctuation identifiers", sql: "SELECT $$, $tag$; SELECT 2", want: []string{"SELECT $$, $tag$", "SELECT 2"}},
		{name: "non dollar strings", sql: "SELECT $1$a;b$1$", want: []string{"SELECT $1$a", "b$1$"}},
		{name: "executable comment", sql: "/*! SELECT 1; SELECT 2 */; /*+ hint */ SELECT 3", want: []string{"/*! SELECT 1; SELECT 2 */", "/*+ hint */ SELECT 3"}},
		{name: "mariadb executable comment", sql: "/*M! SELECT 1; SELECT 2 */; SELECT 3", want: []string{"/*M! SELECT 1; SELECT 2 */", "SELECT 3"}},
		{name: "comment marker in ordinary comment", sql: "/* ordinary /*! marker */; SELECT 1", want: []string{"SELECT 1"}},
		{name: "comment marker in line comment", sql: "-- /*! SELECT 1 */\n; SELECT 2", want: []string{"SELECT 2"}},
		{name: "leading comments retained", sql: "/*! SET @x=1 */\nSELECT 1", want: []string{"/*! SET @x=1 */\nSELECT 1"}},
		{name: "trailing comments ignored", sql: "SELECT 1; /* trailing */ -- done\n", want: []string{"SELECT 1"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := SplitMySQLStatements(test.sql)
			if err != nil || !reflect.DeepEqual(got, test.want) {
				t.Fatalf("SplitMySQLStatements() = %#v, %v; want %#v", got, err, test.want)
			}
		})
	}
}

func TestSplitMySQLStatementsRejectsUnterminatedConstructs(t *testing.T) {
	for _, sql := range []string{"SELECT 'unterminated", `SELECT "unterminated`, "SELECT `unterminated", "SELECT 1 /* unterminated", "/*! SELECT 1", "/*M! SELECT 1", "SELECT 'escape\\"} {
		t.Run(sql, func(t *testing.T) {
			statements, err := SplitMySQLStatements(sql)
			if !errors.Is(err, ErrInvalidMySQLStatement) || statements != nil {
				t.Fatalf("SplitMySQLStatements() = %#v, %v; want closed failure", statements, err)
			}
		})
	}
}
