package dbclient

import "testing"

func TestStatementNeedsConfirmation(t *testing.T) {
	tests := []struct {
		name      string
		kind      Kind
		statement string
		want      bool
	}{
		{"select", MySQL, "SELECT * FROM users", false},
		{"insert", MySQL, "INSERT INTO users VALUES (1)", true},
		{"commented delete", MySQL, "/* note */ DELETE FROM users", true},
		{"second statement", MySQL, "SELECT 1; DROP TABLE users", true},
		{"literal write word", MySQL, "SELECT 'DELETE FROM users'", false},
		{"locking read", MySQL, "SELECT * FROM users FOR UPDATE", true},
		{"cte write", MySQL, "WITH x AS (SELECT 1) DELETE FROM users", true},
		{"cte punctuation bypass", MySQL, "WITH x AS (SELECT 1)DELETE FROM users", true},
		{"select punctuation bypass", MySQL, "SELECT 1)DELETE FROM users", true},
		{"comment separated write", MySQL, "SELECT 1)/* note */DELETE FROM users", true},
		{"shutdown", MySQL, "SHUTDOWN", true},
		{"kill", MySQL, "KILL CONNECTION 12", true},
		{"purge logs", MySQL, "PURGE BINARY LOGS BEFORE '2026-01-01'", true},
		{"unknown mysql", MySQL, "MYSTERY users", true},
		{"redis read", Redis, "GET user:1", false},
		{"quoted redis read", Redis, `GET "user:1"`, false},
		{"redis write", Redis, `SET "user:1" "value"`, true},
		{"redis script", Redis, "EVAL \"return 1\" 0", true},
		{"redis malformed", Redis, `SET "unterminated`, true},
		{"redis sort store", Redis, "SORT list STORE copy", true},
		{"redis sorted set store", Redis, "ZUNIONSTORE target 2 a b", true},
		{"redis bit operation", Redis, "BITOP AND target a b", true},
		{"redis function", Redis, "FCALL function 1 key", true},
		{"redis memory mutation", Redis, "MEMORY PURGE", true},
		{"redis config mutation", Redis, "CONFIG SET maxmemory 0", true},
		{"redis acl", Redis, "ACL SETUSER user +@all", true},
		{"redis debug", Redis, "DEBUG SEGFAULT", true},
		{"redis unknown", Redis, "NEW_WRITE_COMMAND key value", true},
		{"mysql outfile whitespace", MySQL, "SELECT * FROM users INTO\n OUTFILE '/tmp/users'", true},
		{"mysql ambiguous quote mode", MySQL, `SELECT 'it\'s'`, true},
		{"mysql ambiguous quote outfile", MySQL, `SELECT 'x\', 'y\', 'z' INTO OUTFILE '/tmp/x'`, true},
		{"mysql unambiguous backslash", MySQL, `SELECT 'C:\tmp'`, false},
		{"mysql executable comment", MySQL, "SELECT 1 /*! INTO OUTFILE '/tmp/users' */", true},
		{"mysql unterminated comment", MySQL, "SELECT 1 /* DROP TABLE users", true},
		{"mysql hash comment eof", MySQL, "# DROP TABLE users", true},
		{"mysql dash comment eof", MySQL, "-- DROP TABLE users", true},
		{"mysql comment only", MySQL, "/* nothing executable */", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := StatementNeedsConfirmation(test.kind, test.statement); got != test.want {
				t.Fatalf("StatementNeedsConfirmation(%q) = %v, want %v", test.statement, got, test.want)
			}
		})
	}
}

func TestMySQLStatementReturnsRows(t *testing.T) {
	for statement, want := range map[string]bool{
		"SELECT 1": true, "WITH x AS (SELECT 1) SELECT * FROM x": true,
		"SHOW TABLES": true, "EXPLAIN SELECT 1": true, "DESCRIBE users": true,
		"INSERT INTO users VALUES (1)": false, "DELETE FROM users": false,
		"SELECT * FROM users FOR UPDATE": true, "WITH x AS (SELECT 1) SELECT * FROM x FOR SHARE": true,
		"WITH x AS (SELECT 1) DELETE FROM users": false,
	} {
		if got := MySQLStatementReturnsRows(statement); got != want {
			t.Errorf("MySQLStatementReturnsRows(%q) = %v, want %v", statement, got, want)
		}
	}
}
