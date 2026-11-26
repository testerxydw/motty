package dbclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFormatMySQLValue(t *testing.T) {
	t.Parallel()
	timestamp := time.Date(2024, time.January, 2, 3, 4, 5, 123456789, time.UTC)
	for _, test := range []struct {
		name  string
		value any
		want  string
	}{
		{name: "null", value: nil, want: ""},
		{name: "string", value: "hello", want: "hello"},
		{name: "blob", value: []byte{0x00, 0xff, 'x'}, want: string([]byte{0x00, 0xff, 'x'})},
		{name: "time", value: timestamp, want: "2024-01-02T03:04:05.123456789Z"},
		{name: "bool", value: true, want: "true"},
		{name: "int", value: int(-42), want: "-42"},
		{name: "int64", value: int64(-42), want: "-42"},
		{name: "uint64", value: uint64(42), want: "42"},
		{name: "float32", value: float32(1.5), want: "1.5"},
		{name: "float64", value: float64(1.5), want: "1.5"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := formatMySQLValue(test.value); got != test.want {
				t.Fatalf("formatMySQLValue(%#v) = %q; want %q", test.value, got, test.want)
			}
		})
	}
}

func TestMySQLFakeQueryPreservesStatement(t *testing.T) {
	t.Parallel()
	statements := []string{
		"SELECT u.id, o.id FROM users u JOIN orders o ON o.user_id = u.id",
		"SELECT 1 -- keep the trailing comment",
		"SHOW DATABASES",
	}
	replies := []fakeMySQLReply{
		{columns: []fakeMySQLColumn{{name: "id", typ: 0x08}, {name: "id", typ: 0x08}}, rows: [][]fakeMySQLValue{{mysqlBulk("1"), mysqlBulk("2")}}},
		{columns: []fakeMySQLColumn{{name: "1", typ: 0x08}}, rows: [][]fakeMySQLValue{{mysqlBulk("1")}}},
		{columns: []fakeMySQLColumn{{name: "Database", typ: 0xfd}}, rows: [][]fakeMySQLValue{{mysqlBulk("motty")}, {mysqlBulk("lookahead")}}},
	}
	steps := make([]fakeMySQLStep, len(statements))
	for i := range statements {
		steps[i] = fakeMySQLStep{query: statements[i], reply: replies[i]}
	}
	conn := startFakeMySQL(t, fakeMySQLReply{}, steps)
	client, err := Connect(context.Background(), Config{
		Kind: MySQL, Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	for i, statement := range statements {
		result, err := client.Query(context.Background(), statement, len(replies[i].rows))
		if err != nil {
			t.Fatalf("Query %q: %v", statement, err)
		}
		if len(result.Rows) != len(replies[i].rows) || result.Truncated || !reflect.DeepEqual(result.Columns, columnNames(replies[i])) {
			t.Fatalf("Query %q result = %#v", statement, result)
		}
	}
}

func columnNames(reply fakeMySQLReply) []string {
	names := make([]string, len(reply.columns))
	for i, column := range reply.columns {
		names[i] = column.name
	}
	return names
}

func TestMySQLFakeQueryExecAndDefaults(t *testing.T) {
	query := "SELECT id, note, created, payload FROM items;"
	steps := []fakeMySQLStep{{
		query: query,
		reply: fakeMySQLReply{
			columns: []fakeMySQLColumn{{name: "id", typ: 0x08}, {name: "note", typ: 0xfd}, {name: "created", typ: 0x0c}, {name: "payload", typ: 0xfc}},
			rows: [][]fakeMySQLValue{
				{mysqlBulk("1"), mysqlNull(), mysqlBulk("2024-01-02 03:04:05"), {text: string([]byte{0x00, 0xff})}},
				{mysqlBulk("2"), mysqlBulk("note"), mysqlBulk("2024-01-03 04:05:06"), mysqlBulk("blob")},
				{mysqlBulk("3"), mysqlBulk("truncated"), mysqlBulk("2024-01-04 05:06:07"), mysqlBulk("unused")},
			},
		},
	}}
	conn := startFakeMySQL(t, fakeMySQLReply{}, steps)
	execConn := startFakeMySQL(t, fakeMySQLReply{}, []fakeMySQLStep{{
		query: "UPDATE items SET note = 'done' WHERE id = 1", reply: fakeMySQLReply{affected: 7},
	}})
	var dialedNetwork, dialedAddress string
	dials := 0
	client, err := Connect(context.Background(), Config{
		Kind:     MySQL,
		Database: "motty_test",
		Username: "tester",
		Password: "secret",
		Timeout:  2 * time.Second,
		Dial: func(_ context.Context, network, address string) (net.Conn, error) {
			dials++
			if dialedNetwork == "" {
				dialedNetwork, dialedAddress = network, address
			}
			if dials > 1 {
				return execConn, nil
			}
			return conn, nil
		},
	})
	if err != nil {
		t.Fatalf("Connect MySQL: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if dialedAddress != "127.0.0.1:3306" || dialedNetwork == "" {
		t.Fatalf("MySQL dial = %q %q; want registered network and default address", dialedNetwork, dialedAddress)
	}
	if client.Kind() != MySQL {
		t.Fatalf("Kind = %q; want mysql", client.Kind())
	}
	stats := client.mysql.Stats()
	if stats.MaxOpenConnections != mysqlMaxOpen {
		t.Fatalf("MySQL pool max open = %d; want %d", stats.MaxOpenConnections, mysqlMaxOpen)
	}

	result, err := client.Query(context.Background(), query, 2)
	if err != nil {
		t.Fatalf("Query MySQL: %v", err)
	}
	want := Result{
		Columns: []string{"id", "note", "created", "payload"},
		Rows:    [][]string{{"1", "", "2024-01-02T03:04:05Z", string([]byte{0x00, 0xff})}, {"2", "note", "2024-01-03T04:05:06Z", "blob"}},
		Nulls:   [][]bool{{false, true, false, false}, {false, false, false, false}},
		MatchRows: [][]any{
			{int64(1), nil, time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC), []byte{0x00, 0xff}},
			{int64(2), []byte("note"), time.Date(2024, 1, 3, 4, 5, 6, 0, time.UTC), []byte("blob")},
		},
		Truncated: true,
		Notice:    MySQLSessionResetNotice,
	}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("Query result = %#v; want %#v", result, want)
	}

	execResult, err := client.Exec(context.Background(), "UPDATE items SET note = 'done' WHERE id = 1")
	if err != nil {
		t.Fatalf("Exec MySQL: %v", err)
	}
	if execResult.Affected != 7 {
		t.Fatalf("Exec affected = %d; want 7", execResult.Affected)
	}
	if dials != 2 || client.mysqlConn == nil {
		t.Fatalf("dialed %d connections after truncated query and Exec; want 2 with a fresh reserved connection", dials)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Query(ctx, "SELECT 1", 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Query error = %v; want context.Canceled", err)
	}
	if _, err := client.Query(context.Background(), " \t", 1); err == nil {
		t.Fatal("empty Query returned no error")
	}
	if _, err := client.Exec(context.Background(), ""); err == nil {
		t.Fatal("empty Exec returned no error")
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close MySQL: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("second Close MySQL: %v", err)
	}
}

func TestMySQLUsesOneSessionConnection(t *testing.T) {
	t.Parallel()
	statements := []string{"START TRANSACTION", "USE motty_test", "INSERT INTO items VALUES (1)", "COMMIT"}
	var steps []fakeMySQLStep
	for _, statement := range statements {
		steps = append(steps, fakeMySQLStep{query: statement, reply: fakeMySQLReply{affected: 1}})
	}
	conn := startFakeMySQL(t, fakeMySQLReply{}, steps)
	dials := 0
	client, err := Connect(context.Background(), Config{
		Kind: MySQL, Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			dials++
			return conn, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if stats := client.mysql.Stats(); stats.InUse != 1 || stats.MaxOpenConnections != 1 {
		t.Fatalf("MySQL stats = %#v; want one reserved connection", stats)
	}
	for _, statement := range statements {
		if _, err := client.Exec(context.Background(), statement); err != nil {
			t.Fatalf("Exec %q: %v", statement, err)
		}
	}
	if dials != 1 {
		t.Fatalf("dialed %d connections for one session; want 1", dials)
	}
}

func TestMySQLTruncationDiscardsConnectionWithoutDraining(t *testing.T) {
	t.Parallel()
	statement := "SELECT n FROM items"
	blocked := make(chan struct{})
	rows := make([][]fakeMySQLValue, 4)
	for i := range rows {
		rows[i] = []fakeMySQLValue{mysqlBulk(mysqlInteger(i + 1))}
	}
	conn := startFakeMySQL(t, fakeMySQLReply{}, []fakeMySQLStep{{
		query: statement,
		reply: fakeMySQLReply{
			columns: []fakeMySQLColumn{{name: "n", typ: 0x08}},
			rows:    rows,
			blockAt: 3,
			blocked: blocked,
		},
	}})
	execConn := startFakeMySQL(t, fakeMySQLReply{}, []fakeMySQLStep{{
		query: "SELECT 1", reply: fakeMySQLReply{
			columns: []fakeMySQLColumn{{name: "1", typ: 0x08}},
			rows:    [][]fakeMySQLValue{{mysqlBulk("1")}},
		},
	}})
	dials := 0
	client, err := Connect(context.Background(), Config{
		Kind: MySQL, Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			dials++
			if dials > 1 {
				return execConn, nil
			}
			return conn, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := client.Query(ctx, statement, 2)
	if err != nil {
		t.Fatalf("truncated Query waited for unread rows: %v", err)
	}
	if !result.Truncated || result.Notice != MySQLSessionResetNotice || len(result.Rows) != 2 {
		t.Fatalf("truncated Query result = %#v", result)
	}
	select {
	case <-blocked:
	case <-time.After(time.Second):
		t.Fatal("fake server did not reach the unread row")
	}
	if client.mysqlConn != nil {
		t.Fatal("truncated Query retained the physical connection")
	}
	result, err = client.Query(context.Background(), "SELECT 1", 1)
	if err != nil || result.Truncated || !reflect.DeepEqual(result.Rows, [][]string{{"1"}}) {
		t.Fatalf("next Query = %#v, %v; want fresh connection result", result, err)
	}
	if dials != 2 {
		t.Fatalf("dialed %d connections; want a fresh connection after truncation", dials)
	}
}

func TestMySQLCancellationDiscardsConnection(t *testing.T) {
	t.Parallel()
	blocked := make(chan struct{})
	conn := startFakeMySQL(t, fakeMySQLReply{}, []fakeMySQLStep{{
		query: "SELECT n FROM items",
		reply: fakeMySQLReply{
			columns: []fakeMySQLColumn{{name: "n", typ: 0x08}},
			rows:    [][]fakeMySQLValue{{mysqlBulk("1")}},
			blockAt: 0,
			blocked: blocked,
		},
	}})
	execConn := startFakeMySQL(t, fakeMySQLReply{}, []fakeMySQLStep{{
		query: "UPDATE items SET n = 1", reply: fakeMySQLReply{affected: 1},
	}})
	dials := 0
	client, err := Connect(context.Background(), Config{
		Kind: MySQL, Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			dials++
			if dials > 1 {
				return execConn, nil
			}
			return conn, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := client.Query(ctx, "SELECT n FROM items", 1)
		done <- err
	}()
	select {
	case <-blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("fake server did not receive the blocked query")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled Query error = %v; want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled MySQL Query did not return")
	}
	if client.mysqlConn != nil {
		t.Fatal("canceled Query retained the dead physical connection")
	}
	result, err := client.Exec(context.Background(), "UPDATE items SET n = 1")
	if err != nil || result.Affected != 1 {
		t.Fatalf("Exec after cancellation = %#v, %v; want success on a fresh connection", result, err)
	}
	if dials != 2 {
		t.Fatalf("dialed %d connections after cancellation; want 2", dials)
	}
}

func TestMySQLCancellationInterruptsCommandQueueWait(t *testing.T) {
	blocked := make(chan struct{})
	conn := startFakeMySQL(t, fakeMySQLReply{}, []fakeMySQLStep{{
		query: "SELECT n FROM items",
		reply: fakeMySQLReply{
			columns: []fakeMySQLColumn{{name: "n", typ: 0x08}},
			rows:    [][]fakeMySQLValue{{mysqlBulk("1")}},
			blockAt: 0,
			blocked: blocked,
		},
	}})
	client, err := Connect(context.Background(), Config{
		Kind:    MySQL,
		Timeout: 3 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return conn, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	firstCtx, cancelFirst := context.WithCancel(context.Background())
	defer cancelFirst()
	firstDone := make(chan error, 1)
	go func() {
		_, err := client.Query(firstCtx, "SELECT n FROM items", 1)
		firstDone <- err
	}()
	select {
	case <-blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("fake server did not receive the blocking query")
	}

	secondCtx, cancelSecond := context.WithCancel(context.Background())
	defer cancelSecond()
	secondStarted := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		close(secondStarted)
		_, err := client.Query(secondCtx, "SELECT 1", 1)
		secondDone <- err
	}()
	<-secondStarted
	cancelSecond()
	select {
	case err := <-secondDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("queued Query error = %v; want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled queued MySQL Query waited for the active command")
	}
	select {
	case err := <-firstDone:
		t.Fatalf("active Query returned while its server reply was blocked: %v", err)
	default:
	}
	cancelFirst()
	select {
	case err := <-firstDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("active Query error = %v; want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("active MySQL Query did not stop after cancellation")
	}
}

func TestMySQLDefaultRowLimit(t *testing.T) {
	statement := "SELECT n FROM items"
	rows := make([][]fakeMySQLValue, 1001)
	for i := range rows {
		rows[i] = []fakeMySQLValue{mysqlBulk(mysqlInteger(i + 1))}
	}
	conn := startFakeMySQL(t, fakeMySQLReply{}, []fakeMySQLStep{{
		query: statement,
		reply: fakeMySQLReply{columns: []fakeMySQLColumn{{name: "n", typ: 0x08}}, rows: rows},
	}})
	client, err := Connect(context.Background(), Config{
		Kind:    MySQL,
		Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return conn, nil
		},
	})
	if err != nil {
		t.Fatalf("Connect MySQL: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	result, err := client.Query(context.Background(), statement, 0)
	if err != nil {
		t.Fatalf("Query MySQL: %v", err)
	}
	if len(result.Rows) != 1000 || !result.Truncated || result.Notice != MySQLSessionResetNotice || client.mysqlConn != nil {
		t.Fatalf("default limit returned %d rows, truncated=%v notice=%q reserved=%v; want 1000, true, reset notice, no reserved connection", len(result.Rows), result.Truncated, result.Notice, client.mysqlConn != nil)
	}
	if result.Rows[0][0] != "1" || result.Rows[999][0] != "1000" {
		t.Fatalf("default limit rows = %q ... %q; want 1 ... 1000", result.Rows[0][0], result.Rows[999][0])
	}
}

type countingMySQLRows struct {
	rows      int
	nextCalls int
	scanCalls int
}

func (r *countingMySQLRows) Columns() ([]string, error) { return []string{"n"}, nil }
func (r *countingMySQLRows) Next() bool {
	r.nextCalls++
	return r.nextCalls <= r.rows
}
func (r *countingMySQLRows) Scan(dest ...any) error {
	r.scanCalls++
	*dest[0].(*any) = fmt.Sprint(r.scanCalls)
	return nil
}
func (r *countingMySQLRows) Err() error { return nil }

func TestReadMySQLRowsScansAtMostLimitPlusOne(t *testing.T) {
	t.Parallel()
	rows := &countingMySQLRows{rows: 10}
	result, err := readMySQLRows(rows, 2)
	if err != nil {
		t.Fatal(err)
	}
	if rows.nextCalls != 3 || rows.scanCalls != 3 {
		t.Fatalf("Next called %d times, Scan called %d times; want 3 each", rows.nextCalls, rows.scanCalls)
	}
	if !result.Truncated || !reflect.DeepEqual(result.Rows, [][]string{{"1"}, {"2"}}) {
		t.Fatalf("result = %#v", result)
	}

	exact := &countingMySQLRows{rows: 2}
	result, err = readMySQLRows(exact, 2)
	if err != nil {
		t.Fatal(err)
	}
	if exact.scanCalls != 2 || result.Truncated {
		t.Fatalf("exact limit scanned %d rows, result = %#v", exact.scanCalls, result)
	}
}

func TestReadMySQLRowsCapsPositiveLimitForNullRows(t *testing.T) {
	t.Parallel()
	values := make([][]any, maxMySQLRows+1)
	for i := range values {
		values[i] = []any{nil}
	}
	rows := &boundedMySQLRows{values: values}
	result, err := readMySQLRows(rows, maxMySQLRows+1)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != maxMySQLRows || !result.Truncated || result.ValueTruncated {
		t.Fatalf("row-cap result: rows=%d truncated=%v valueTruncated=%v", len(result.Rows), result.Truncated, result.ValueTruncated)
	}
	if rows.index != maxMySQLRows+1 {
		t.Fatalf("scanned %d rows; want limit plus one look-ahead", rows.index)
	}
}

type boundedMySQLRows struct {
	values [][]any
	index  int
}

func (r *boundedMySQLRows) Columns() ([]string, error) { return []string{"value"}, nil }
func (r *boundedMySQLRows) Next() bool {
	if r.index >= len(r.values) {
		return false
	}
	r.index++
	return true
}
func (r *boundedMySQLRows) Scan(dest ...any) error {
	*dest[0].(*any) = r.values[r.index-1][0]
	return nil
}
func (r *boundedMySQLRows) Err() error { return nil }

func TestReadMySQLRowsBoundsFieldAndTotalSize(t *testing.T) {
	field := &boundedMySQLRows{values: [][]any{{[]byte(strings.Repeat("a", mysqlMaxFieldBytes+16))}}}
	result, err := readMySQLRows(field, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || !result.ValueTruncated || result.MatchRows != nil || len(result.Rows) != 1 || len(result.Rows[0][0]) != mysqlMaxFieldBytes {
		t.Fatalf("field-bound result: rows=%d bytes=%d truncated=%v valueTruncated=%v nativeRows=%#v", len(result.Rows), len(result.Rows[0][0]), result.Truncated, result.ValueTruncated, result.MatchRows)
	}

	values := make([][]any, mysqlMaxResultBytes/mysqlMaxFieldBytes+1)
	for i := range values {
		values[i] = []any{strings.Repeat("b", mysqlMaxFieldBytes)}
	}
	rows := &boundedMySQLRows{values: values}
	result, err = readMySQLRows(rows, 10)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, row := range result.Rows {
		total += len(row[0])
	}
	if !result.Truncated || len(result.Rows) != mysqlMaxResultBytes/mysqlMaxFieldBytes || total != mysqlMaxResultBytes {
		t.Fatalf("total-bound result: rows=%d bytes=%d truncated=%v", len(result.Rows), total, result.Truncated)
	}
}

func TestMySQLMetadataAndWriteStatementsStaySafe(t *testing.T) {
	t.Parallel()
	steps := []fakeMySQLStep{
		{
			query: "SHOW TABLES;",
			reply: fakeMySQLReply{
				columns: []fakeMySQLColumn{{name: "Tables_in_db", typ: 0xfd}},
				rows:    [][]fakeMySQLValue{{mysqlBulk("a")}, {mysqlBulk("b")}, {mysqlBulk("lookahead")}},
			},
		},
		{
			query: "SHOW CREATE TABLE items;",
			reply: fakeMySQLReply{
				columns: []fakeMySQLColumn{{name: "Table", typ: 0xfd}, {name: "Create Table", typ: 0xfd}},
				rows:    [][]fakeMySQLValue{{mysqlBulk("items"), mysqlBulk("CREATE TABLE items (id INT)")}, {mysqlBulk("lookahead"), mysqlBulk("unused")}},
			},
		},
		{query: " DELETE FROM items WHERE id = 1; ", reply: fakeMySQLReply{affected: 4}},
	}
	conn := startFakeMySQL(t, fakeMySQLReply{}, steps)
	client, err := Connect(context.Background(), Config{
		Kind:    MySQL,
		Timeout: 2 * time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return conn, nil
		},
	})
	if err != nil {
		t.Fatalf("Connect MySQL: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	result, err := client.Query(context.Background(), "SHOW TABLES;", 3)
	if err != nil {
		t.Fatalf("Query SHOW TABLES: %v", err)
	}
	if result.Truncated || !reflect.DeepEqual(result.Rows, [][]string{{"a"}, {"b"}, {"lookahead"}}) {
		t.Fatalf("SHOW TABLES result = %#v", result)
	}
	result, err = client.Query(context.Background(), "SHOW CREATE TABLE items;", 2)
	if err != nil {
		t.Fatalf("Query SHOW CREATE TABLE: %v", err)
	}
	if result.Truncated || !reflect.DeepEqual(result.Rows, [][]string{{"items", "CREATE TABLE items (id INT)"}, {"lookahead", "unused"}}) {
		t.Fatalf("SHOW CREATE TABLE result = %#v", result)
	}
	result, err = client.Exec(context.Background(), " DELETE FROM items WHERE id = 1; ")
	if err != nil || result.Affected != 4 {
		t.Fatalf("Exec DELETE = %#v, %v", result, err)
	}
}

func TestMySQLPingFailure(t *testing.T) {
	conn := startFakeMySQL(t, fakeMySQLReply{failure: "access denied for tester"}, nil)
	client, err := Connect(context.Background(), Config{
		Kind:    MySQL,
		Timeout: time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return conn, nil
		},
	})
	if client != nil {
		_ = client.Close()
		t.Fatal("Connect returned a client after Ping failure")
	}
	if err == nil || !strings.Contains(err.Error(), "ping MySQL") || !strings.Contains(err.Error(), "access denied") {
		t.Fatalf("Connect error = %v; want clear Ping authentication error", err)
	}
}
