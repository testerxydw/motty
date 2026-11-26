package dbclient

import (
	"context"
	"crypto/tls"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
)

const (
	mysqlMaxOpen            = 1
	mysqlMaxIdle            = 1
	mysqlMaxPacketBytes     = 16 << 20
	mysqlMaxFieldBytes      = 1 << 20
	mysqlMaxResultBytes     = 8 << 20
	mysqlTruncatedMarker    = "..."
	MySQLSessionResetNotice = "mysql-session-reset-after-truncation"
)

func connectMySQL(ctx context.Context, cfg Config) (*Client, error) {
	driverCfg := mysqldriver.NewConfig()
	driverCfg.Addr = cfg.Address
	driverCfg.Net = "tcp"
	driverCfg.User = cfg.Username
	driverCfg.Passwd = cfg.Password
	driverCfg.DBName = cfg.Database
	driverCfg.ParseTime = true
	driverCfg.InterpolateParams = true
	driverCfg.Timeout = cfg.Timeout
	driverCfg.ReadTimeout = cfg.Timeout
	driverCfg.WriteTimeout = cfg.Timeout
	driverCfg.MaxAllowedPacket = mysqlMaxPacketBytes

	var dialName, tlsName string
	var err error
	if cfg.Dial != nil {
		dialName, err = registrationName("mysql-dial")
		if err != nil {
			return nil, err
		}
	}
	if cfg.TLS {
		tlsName, err = registrationName("mysql-tls")
		if err != nil {
			return nil, err
		}
		serverName, err := tlsServerName(cfg.Address, cfg.ServerName)
		if err != nil {
			return nil, err
		}
		if err := mysqldriver.RegisterTLSConfig(tlsName, &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: serverName,
		}); err != nil {
			return nil, fmt.Errorf("dbclient: register MySQL TLS: %w", err)
		}
		driverCfg.TLSConfig = tlsName
	}
	if dialName != "" {
		mysqldriver.RegisterDialContext(dialName, func(ctx context.Context, address string) (net.Conn, error) {
			return cfg.Dial(ctx, "tcp", address)
		})
		driverCfg.Net = dialName
	}

	db, err := sql.Open("mysql", driverCfg.FormatDSN())
	if err != nil {
		if tlsName != "" {
			mysqldriver.DeregisterTLSConfig(tlsName)
		}
		if dialName != "" {
			mysqldriver.DeregisterDialContext(dialName)
		}
		return nil, fmt.Errorf("dbclient: open MySQL %s: %w", cfg.Address, err)
	}
	db.SetMaxOpenConns(mysqlMaxOpen)
	db.SetMaxIdleConns(mysqlMaxIdle)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)

	pingCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	err = db.PingContext(pingCtx)
	cancel()
	if err != nil {
		_ = db.Close()
		if tlsName != "" {
			mysqldriver.DeregisterTLSConfig(tlsName)
		}
		if dialName != "" {
			mysqldriver.DeregisterDialContext(dialName)
		}
		return nil, fmt.Errorf("dbclient: ping MySQL %s: %w", cfg.Address, err)
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		if tlsName != "" {
			mysqldriver.DeregisterTLSConfig(tlsName)
		}
		if dialName != "" {
			mysqldriver.DeregisterDialContext(dialName)
		}
		return nil, fmt.Errorf("dbclient: reserve MySQL connection %s: %w", cfg.Address, err)
	}
	client := &Client{kind: MySQL, mysql: db, mysqlConn: conn, tlsConfig: tlsName, dialConfig: dialName, timeout: cfg.Timeout}
	ready := false
	defer func() {
		if !ready {
			_ = client.Close()
		}
	}()

	ready = true
	return client, nil
}

func (c *Client) reserveMySQLConnection(ctx context.Context) error {
	if c.mysqlConn != nil {
		return nil
	}
	conn, err := c.mysql.Conn(ctx)
	if err != nil {
		return err
	}
	c.mysqlConn = conn
	return nil
}

func (c *Client) discardMySQLConnection() error {
	conn := c.mysqlConn
	if conn == nil {
		return nil
	}
	// Rows.Close drains unread packets, so discard the physical connection first.
	err := conn.Raw(func(driverConn any) error {
		_ = driverConn.(interface{ Close() error }).Close()
		return driver.ErrBadConn
	})
	c.mysqlConn = nil
	if closeErr := conn.Close(); closeErr != nil && !errors.Is(closeErr, sql.ErrConnDone) {
		err = errors.Join(err, closeErr)
	}
	if err != nil && !errors.Is(err, driver.ErrBadConn) && !errors.Is(err, sql.ErrConnDone) {
		return err
	}
	return nil
}

func mysqlConnectionUnusable(ctx context.Context, err error) bool {
	if ctx != nil && ctx.Err() != nil {
		return true
	}
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, sql.ErrConnDone) ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

func (c *Client) queryMySQL(ctx context.Context, statement string, limit int) (Result, error) {
	if c == nil || c.mysql == nil || c.kind != MySQL {
		return Result{}, errClientClosed
	}
	ctx, cancel, err := c.beginCommand(ctx)
	if err != nil {
		return Result{}, err
	}
	defer c.endCommand(cancel)
	if strings.TrimSpace(statement) == "" {
		return Result{}, errors.New("dbclient: empty MySQL statement")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := c.reserveMySQLConnection(ctx); err != nil {
		return Result{}, fmt.Errorf("dbclient: reserve MySQL connection: %w", err)
	}

	rows, err := c.mysqlConn.QueryContext(ctx, statement)
	if err != nil {
		queryErr := fmt.Errorf("dbclient: MySQL query: %w", err)
		if mysqlConnectionUnusable(ctx, err) {
			if resetErr := c.discardMySQLConnection(); resetErr != nil {
				queryErr = errors.Join(queryErr, fmt.Errorf("dbclient: reset MySQL connection after query failure: %w", resetErr))
			}
		}
		return Result{}, queryErr
	}

	result, readErr := readMySQLRows(rows, limit)
	var resetErr error
	if result.Truncated {
		result.Notice = MySQLSessionResetNotice
		resetErr = c.discardMySQLConnection()
	} else if readErr != nil && mysqlConnectionUnusable(ctx, readErr) {
		resetErr = c.discardMySQLConnection()
	}
	_ = rows.Close()
	if resetErr != nil {
		resetErr = fmt.Errorf("dbclient: reset MySQL connection after query failure: %w", resetErr)
		if readErr != nil {
			return result, errors.Join(readErr, resetErr)
		}
		return result, resetErr
	}
	return result, readErr
}

type mysqlRows interface {
	Columns() ([]string, error)
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func readMySQLRows(rows mysqlRows, limit int) (Result, error) {
	limit = normalizeLimit(limit)
	columns, err := rows.Columns()
	if err != nil {
		return Result{}, fmt.Errorf("dbclient: MySQL columns: %w", err)
	}
	result := Result{Columns: columns, Rows: make([][]string, 0, min(limit, 16)), Nulls: make([][]bool, 0, min(limit, 16)), MatchRows: make([][]any, 0, min(limit, 16))}
	values := make([]any, len(columns))
	dest := make([]any, len(values))
	resultBytes := 0
	for i := range values {
		dest[i] = &values[i]
	}
	for rows.Next() {
		if resultBytes >= mysqlMaxResultBytes {
			result.Truncated = true
			break
		}
		if err := rows.Scan(dest...); err != nil {
			return result, fmt.Errorf("dbclient: MySQL scan row %d: %w", len(result.Rows), err)
		}
		// Read one look-ahead row to detect truncation, but never scan more
		// than limit+1 rows from the server.
		if len(result.Rows) == limit {
			result.Truncated = true
			break
		}
		row := make([]string, len(values))
		nulls := make([]bool, len(values))
		match := make([]any, len(values))
		for i, value := range values {
			nulls[i] = value == nil
			size := mysqlValueSize(value)
			budget := min(mysqlMaxFieldBytes, mysqlMaxResultBytes-resultBytes)
			if size > budget {
				result.Truncated, result.ValueTruncated = true, true
			}
			if budget == 0 {
				result.ValueTruncated = true
				break
			}
			prefix := budget
			if size > budget {
				prefix = max(0, budget-len(mysqlTruncatedMarker))
			}
			text := formatMySQLValue(value)
			truncated := len(text) > prefix
			if truncated {
				text = strings.ToValidUTF8(text[:prefix], "") + mysqlTruncatedMarker
				result.ValueTruncated = true
			} else {
				match[i] = cloneMySQLValue(value)
			}
			row[i] = text
			resultBytes += len(text)
		}
		result.Rows = append(result.Rows, row)
		result.Nulls = append(result.Nulls, nulls)
		if result.ValueTruncated {
			result.MatchRows = nil
		} else {
			result.MatchRows = append(result.MatchRows, match)
		}
		if resultBytes >= mysqlMaxResultBytes {
			result.Truncated = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("dbclient: MySQL rows: %w", err)
	}
	return result, nil
}

func cloneMySQLValue(value any) any {
	if data, ok := value.([]byte); ok {
		return append([]byte(nil), data...)
	}
	return value
}

func mysqlValueSize(value any) int {
	switch value := value.(type) {
	case string:
		return len(value)
	case []byte:
		return len(value)
	default:
		return len(formatMySQLValue(value))
	}
}

func (c *Client) execMySQL(ctx context.Context, statement string, args ...any) (Result, error) {
	if c == nil || c.mysql == nil || c.kind != MySQL {
		return Result{}, errClientClosed
	}
	ctx, cancel, err := c.beginCommand(ctx)
	if err != nil {
		return Result{}, err
	}
	defer c.endCommand(cancel)
	if strings.TrimSpace(statement) == "" {
		return Result{}, errors.New("dbclient: empty MySQL statement")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := c.reserveMySQLConnection(ctx); err != nil {
		return Result{}, fmt.Errorf("dbclient: reserve MySQL connection: %w", err)
	}

	execResult, err := c.mysqlConn.ExecContext(ctx, statement, args...)
	if err != nil {
		execErr := fmt.Errorf("dbclient: MySQL exec: %w", err)
		if mysqlConnectionUnusable(ctx, err) {
			if resetErr := c.discardMySQLConnection(); resetErr != nil {
				execErr = errors.Join(execErr, fmt.Errorf("dbclient: reset MySQL connection after exec failure: %w", resetErr))
			}
		}
		return Result{}, execErr
	}
	affected, err := execResult.RowsAffected()
	if err != nil {
		return Result{}, fmt.Errorf("dbclient: MySQL affected rows: %w", err)
	}
	return Result{Affected: affected}, nil
}

func mysqlLeadingKeyword(statement string) (string, int) {
	pos := skipMySQLSpaceAndComments(statement, 0)
	start := pos
	for pos < len(statement) && isMySQLLetter(statement[pos]) {
		pos++
	}
	if start == pos {
		return "", start
	}
	return strings.ToUpper(statement[start:pos]), pos
}

func mysqlWithSelect(statement string) bool {
	pos := skipMySQLSpaceAndComments(statement, 0)
	if word, next := mysqlWord(statement, pos); strings.EqualFold(word, "RECURSIVE") {
		pos = next
	}
	depth := 0
	afterAS := false
	inBody := false
	closed := false
	for pos < len(statement) {
		pos = skipMySQLSpaceAndComments(statement, pos)
		if pos >= len(statement) {
			break
		}
		switch statement[pos] {
		case '\'', '"', '`':
			next, ok, ambiguous := skipMySQLQuoted(statement, pos)
			if !ok || ambiguous {
				return false
			}
			pos = next
			continue
		case '(':
			depth++
			if depth == 1 && afterAS {
				inBody = true
			}
			pos++
			continue
		case ')':
			if depth == 0 {
				return false
			}
			depth--
			if depth == 0 && inBody {
				inBody = false
				closed = true
			}
			pos++
			continue
		case ',':
			if depth == 0 && closed {
				closed = false
				afterAS = false
			}
			pos++
			continue
		}
		if depth > 0 {
			pos++
			continue
		}
		word, next := mysqlWord(statement, pos)
		if word == "" {
			return false
		}
		pos = next
		if closed {
			return strings.EqualFold(word, "SELECT")
		}
		if strings.EqualFold(word, "AS") {
			afterAS = true
			continue
		}
		if afterAS && (strings.EqualFold(word, "NOT") || strings.EqualFold(word, "MATERIALIZED")) {
			continue
		}
		if afterAS {
			return false
		}
	}
	return false
}

func mysqlWord(statement string, pos int) (string, int) {
	pos = skipMySQLSpaceAndComments(statement, pos)
	start := pos
	for pos < len(statement) && (isMySQLLetter(statement[pos]) || statement[pos] == '_' || statement[pos] == '$') {
		pos++
	}
	return statement[start:pos], pos
}

func isMySQLLetter(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
}

func skipMySQLSpaceAndComments(statement string, pos int) int {
	for pos < len(statement) {
		switch statement[pos] {
		case ' ', '\t', '\r', '\n', '\v', '\f':
			pos++
			continue
		case '#':
			if newline := strings.IndexByte(statement[pos:], '\n'); newline >= 0 {
				pos += newline + 1
				continue
			}
			return len(statement)
		case '-':
			if strings.HasPrefix(statement[pos:], "--") && (pos+2 == len(statement) || statement[pos+2] == ' ' || statement[pos+2] == '\t' || statement[pos+2] == '\r' || statement[pos+2] == '\n') {
				if newline := strings.IndexByte(statement[pos:], '\n'); newline >= 0 {
					pos += newline + 1
					continue
				}
				return len(statement)
			}
		case '/':
			if strings.HasPrefix(statement[pos:], "/*") {
				// Executable version comments may contain a statement verb; do
				// not classify or rewrite them as ordinary whitespace.
				if strings.HasPrefix(statement[pos:], "/*!") {
					return pos
				}
				if end := strings.Index(statement[pos+2:], "*/"); end >= 0 {
					pos += end + 4
					continue
				}
				return len(statement)
			}
		}
		break
	}
	return pos
}

func skipMySQLQuoted(statement string, pos int) (int, bool, bool) {
	quote := statement[pos]
	pos++
	ambiguous := false
	for pos < len(statement) {
		if statement[pos] == '\\' && quote != '`' {
			// The session sql_mode determines whether this quote is escaped or closes the literal.
			if pos+1 < len(statement) && statement[pos+1] == quote {
				ambiguous = true
			}
			pos += 2
			continue
		}
		if statement[pos] == quote {
			if pos+1 < len(statement) && statement[pos+1] == quote {
				pos += 2
				continue
			}
			return pos + 1, true, ambiguous
		}
		pos++
	}
	return pos, false, ambiguous
}

func formatMySQLValue(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	case []byte:
		return string(value)
	case time.Time:
		return value.Format(time.RFC3339Nano)
	case bool:
		return strconv.FormatBool(value)
	case int:
		return strconv.Itoa(value)
	case int8:
		return strconv.FormatInt(int64(value), 10)
	case int16:
		return strconv.FormatInt(int64(value), 10)
	case int32:
		return strconv.FormatInt(int64(value), 10)
	case int64:
		return strconv.FormatInt(value, 10)
	case uint:
		return strconv.FormatUint(uint64(value), 10)
	case uint8:
		return strconv.FormatUint(uint64(value), 10)
	case uint16:
		return strconv.FormatUint(uint64(value), 10)
	case uint32:
		return strconv.FormatUint(uint64(value), 10)
	case uint64:
		return strconv.FormatUint(value, 10)
	case float32:
		return strconv.FormatFloat(float64(value), 'g', -1, 32)
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64)
	default:
		return fmt.Sprint(value)
	}
}
