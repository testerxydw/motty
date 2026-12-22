package dbclient

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func connectFakeTransactionMySQL(t *testing.T, steps []fakeMySQLStep) *Client {
	t.Helper()
	conn := startFakeMySQL(t, fakeMySQLReply{}, steps)
	client, err := Connect(context.Background(), Config{
		Kind: MySQL, Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func selectOneTransactionStep() fakeMySQLStep {
	return fakeMySQLStep{
		query: "SELECT 1",
		reply: fakeMySQLReply{
			columns: []fakeMySQLColumn{{name: "1", typ: 0x08}},
			rows:    [][]fakeMySQLValue{{mysqlBulk("1")}},
		},
	}
}

func TestMySQLExecTransactionCommitsWithParameters(t *testing.T) {
	t.Parallel()
	client := connectFakeTransactionMySQL(t, []fakeMySQLStep{
		{query: "START TRANSACTION"},
		{query: "UPDATE items SET name = 'Grace' WHERE id = 1", reply: fakeMySQLReply{affected: 1}},
		{query: "DELETE FROM items WHERE id = 2", reply: fakeMySQLReply{affected: 1}},
		{query: "COMMIT"},
	})
	results, err := client.ExecTransaction(context.Background(), []Statement{
		{Statement: "UPDATE items SET name = ? WHERE id = ?", Args: []any{"Grace", 1}},
		{Statement: "DELETE FROM items WHERE id = 2"},
	}, func(_ int, result Result) error {
		if result.Affected != 1 {
			return errors.New("unexpected affected rows")
		}
		return nil
	})
	if err != nil || len(results) != 2 || results[0].Affected != 1 || results[1].Affected != 1 {
		t.Fatalf("transaction results=%+v error=%v", results, err)
	}
}

func TestMySQLExecTransactionValidationFailureRollsBack(t *testing.T) {
	t.Parallel()
	client := connectFakeTransactionMySQL(t, []fakeMySQLStep{
		{query: "START TRANSACTION"},
		{query: "UPDATE items SET n = 1", reply: fakeMySQLReply{affected: 1}},
		{query: "UPDATE items SET n = 2", reply: fakeMySQLReply{affected: 1}},
		{query: "ROLLBACK"},
		selectOneTransactionStep(),
	})
	rejected := errors.New("unexpected affected rows")
	_, err := client.ExecTransaction(context.Background(), []Statement{
		{Statement: "UPDATE items SET n = 1"},
		{Statement: "UPDATE items SET n = 2"},
	}, func(index int, _ Result) error {
		if index == 1 {
			return rejected
		}
		return nil
	})
	var statementErr *StatementError
	if !errors.Is(err, rejected) || !errors.As(err, &statementErr) || statementErr.Index != 1 || !statementErr.RolledBack {
		t.Fatalf("validation failure error=%v details=%+v", err, statementErr)
	}
	result, err := client.Query(context.Background(), "SELECT 1", 1)
	if err != nil || len(result.Rows) != 1 || result.Rows[0][0] != "1" {
		t.Fatalf("query after rollback = %#v, error=%v", result, err)
	}
}

func TestMySQLExecTransactionExecFailureRollsBack(t *testing.T) {
	t.Parallel()
	client := connectFakeTransactionMySQL(t, []fakeMySQLStep{
		{query: "START TRANSACTION"},
		{query: "UPDATE items SET n = 1", reply: fakeMySQLReply{affected: 1}},
		{query: "UPDATE items SET n = 2", reply: fakeMySQLReply{failure: "boom"}},
		{query: "ROLLBACK"},
		selectOneTransactionStep(),
	})
	_, err := client.ExecTransaction(context.Background(), []Statement{
		{Statement: "UPDATE items SET n = 1"},
		{Statement: "UPDATE items SET n = 2"},
		{Statement: "UPDATE items SET n = 3"},
	}, nil)
	var statementErr *StatementError
	if !strings.Contains(err.Error(), "boom") || !errors.As(err, &statementErr) || statementErr.Index != 1 || !statementErr.RolledBack {
		t.Fatalf("exec failure error=%v details=%+v", err, statementErr)
	}
	result, err := client.Query(context.Background(), "SELECT 1", 1)
	if err != nil || len(result.Rows) != 1 || result.Rows[0][0] != "1" {
		t.Fatalf("query after rollback = %#v, error=%v", result, err)
	}
}

func TestMySQLExecTransactionCancellationStillRollsBack(t *testing.T) {
	t.Parallel()
	client := connectFakeTransactionMySQL(t, []fakeMySQLStep{
		{query: "START TRANSACTION"},
		{query: "UPDATE items SET n = 1", reply: fakeMySQLReply{affected: 1}},
		{query: "ROLLBACK"},
		selectOneTransactionStep(),
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := client.ExecTransaction(ctx, []Statement{
		{Statement: "UPDATE items SET n = 1"},
		{Statement: "UPDATE items SET n = 2"},
	}, func(int, Result) error {
		cancel()
		return nil
	})
	var statementErr *StatementError
	if !errors.Is(err, context.Canceled) || !errors.As(err, &statementErr) || !statementErr.RolledBack {
		t.Fatalf("canceled transaction error=%v details=%+v", err, statementErr)
	}
	result, err := client.Query(context.Background(), "SELECT 1", 1)
	if err != nil || len(result.Rows) != 1 || result.Rows[0][0] != "1" {
		t.Fatalf("query after canceled rollback = %#v, error=%v", result, err)
	}
}

func TestMySQLExecTransactionRollbackFailureDiscardsConnection(t *testing.T) {
	t.Parallel()
	client := connectFakeTransactionMySQL(t, []fakeMySQLStep{
		{query: "START TRANSACTION"},
		{query: "UPDATE items SET n = 1", reply: fakeMySQLReply{affected: 1}},
		{query: "UPDATE items SET n = 2", reply: fakeMySQLReply{failure: "boom"}},
		{query: "ROLLBACK", reply: fakeMySQLReply{failure: "rollback denied"}},
	})
	_, err := client.ExecTransaction(context.Background(), []Statement{
		{Statement: "UPDATE items SET n = 1"},
		{Statement: "UPDATE items SET n = 2"},
	}, nil)
	var statementErr *StatementError
	if !errors.As(err, &statementErr) || statementErr.Index != 1 || statementErr.RolledBack || !strings.Contains(err.Error(), "rollback denied") {
		t.Fatalf("rollback failure error=%v details=%+v", err, statementErr)
	}
	if client.mysqlConn != nil {
		t.Fatal("rollback failure retained the connection")
	}
}

func TestMySQLExecTransactionEmptyIsNoop(t *testing.T) {
	t.Parallel()
	client := connectFakeTransactionMySQL(t, nil)
	if results, err := client.ExecTransaction(context.Background(), nil, nil); err != nil || len(results) != 0 {
		t.Fatalf("empty transaction results=%+v error=%v", results, err)
	}
}
