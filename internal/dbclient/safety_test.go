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
		{"show", MySQL, "SHOW TABLES FROM app", false},
		{"explain", MySQL, "EXPLAIN SELECT * FROM users", false},
		{"insert", MySQL, "INSERT INTO users VALUES (1)", true},
		{"update", MySQL, "UPDATE users SET name = 'Ada'", true},
		{"delete", MySQL, "DELETE FROM users WHERE id = 1", true},
		{"ddl", MySQL, "ALTER TABLE users ADD COLUMN note TEXT", true},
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
		{"second statement shutdown", MySQL, "SELECT 1; SHUTDOWN", true},
		{"second statement kill", MySQL, "SELECT 1; KILL CONNECTION 12", true},
		{"second statement purge", MySQL, "SELECT 1; PURGE BINARY LOGS BEFORE '2026-01-01'", true},
		{"select into variable", MySQL, "SELECT 1 INTO @value", true},
		{"literal into word", MySQL, "SELECT ' INTO '", false},
		{"unknown mysql", MySQL, "MYSTERY users", true},
		{"redis read", Redis, "GET user:1", false},
		{"redis ping", Redis, "PING", false},
		{"redis echo", Redis, "ECHO hello", false},
		{"redis select", Redis, "SELECT 2", true},
		{"redis auth", Redis, "AUTH user pass", true},
		{"redis hello", Redis, "HELLO 3", true},
		{"redis quit", Redis, "QUIT", true},
		{"redis empty key", Redis, `GET ""`, false},
		{"redis multi read", Redis, "MGET a b", false},
		{"redis scan", Redis, "SCAN 0 MATCH user:* COUNT 20", false},
		{"redis hash scan", Redis, "HSCAN user:1 0 COUNT 20", false},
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
		{"mysql dollar identifier outfile", MySQL, "SELECT $$ INTO OUTFILE '/tmp/x' FROM t AS $$", true},
		{"mysql dollar identifier containing delete letters", MySQL, "SELECT $$DELETE FROM users$$", false},
		{"mysql dollar identifier split write", MySQL, "SELECT $a$ FROM t; DELETE FROM u WHERE id = $a$", true},
		{"mysql dollar identifiers read", MySQL, "SELECT $a$, $$ FROM t", false},
		{"mysql write after dollar identifiers", MySQL, "SELECT $$/* comment */$$; DELETE FROM users", true},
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
			if got := StatementMayWrite(test.kind, test.statement); got != test.want {
				t.Fatalf("StatementMayWrite(%q) = %v, want %v", test.statement, got, test.want)
			}
		})
	}
}

func TestRedisSessionCommand(t *testing.T) {
	tests := map[string]string{
		"SELECT 2":          "SELECT",
		"  select 2  ":      "SELECT",
		`"SELECT" 2`:        "SELECT",
		"AUTH user pass":    "AUTH",
		"hello 3":           "HELLO",
		"QUIT":              "QUIT",
		"GET key":           "",
		"":                  "",
		`SELECT "unclosed`:  "",
		`GET "unterminated`: "",
	}
	for statement, want := range tests {
		if got := RedisSessionCommand(statement); got != want {
			t.Errorf("RedisSessionCommand(%q) = %q, want %q", statement, got, want)
		}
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
