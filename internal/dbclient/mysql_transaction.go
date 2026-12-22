package dbclient

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Statement is a parameterized MySQL statement executed inside a transaction.
type Statement struct {
	Statement string
	Args      []any
}

// StatementError reports which transaction statement failed and whether the
// transaction was rolled back.
type StatementError struct {
	Index      int
	Err        error
	RolledBack bool
}

func (e *StatementError) Error() string { return e.Err.Error() }
func (e *StatementError) Unwrap() error { return e.Err }

// ExecTransaction runs MySQL statements in one transaction on the reserved
// connection. Any execution error, context cancellation, or validation error
// rolls the whole transaction back.
func (c *Client) ExecTransaction(ctx context.Context, statements []Statement, validate func(int, Result) error) ([]Result, error) {
	if c == nil || c.kind != MySQL || c.mysql == nil {
		return nil, errClientClosed
	}
	if len(statements) == 0 {
		return nil, nil
	}
	ctx, cancel, err := c.beginCommand(ctx)
	if err != nil {
		return nil, err
	}
	defer c.endCommand(cancel)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := c.reserveMySQLConnection(ctx); err != nil {
		return nil, fmt.Errorf("dbclient: reserve MySQL connection: %w", err)
	}
	if _, err := c.mysqlConn.ExecContext(ctx, "START TRANSACTION"); err != nil {
		startErr := fmt.Errorf("dbclient: MySQL start transaction: %w", err)
		if mysqlConnectionUnusable(ctx, err) {
			if resetErr := c.discardMySQLConnection(); resetErr != nil {
				startErr = errors.Join(startErr, fmt.Errorf("dbclient: reset MySQL connection after transaction failure: %w", resetErr))
			}
		}
		return nil, startErr
	}

	results := make([]Result, 0, len(statements))
	failedIndex := -1
	var failure error
	for index, statement := range statements {
		if err := ctx.Err(); err != nil {
			failedIndex, failure = index, err
			break
		}
		if strings.TrimSpace(statement.Statement) == "" {
			failedIndex, failure = index, errors.New("dbclient: empty MySQL statement")
			break
		}
		execResult, err := c.mysqlConn.ExecContext(ctx, statement.Statement, statement.Args...)
		if err != nil {
			failedIndex, failure = index, fmt.Errorf("dbclient: MySQL exec: %w", err)
			break
		}
		affected, err := execResult.RowsAffected()
		if err != nil {
			failedIndex, failure = index, fmt.Errorf("dbclient: MySQL affected rows: %w", err)
			break
		}
		result := Result{Affected: affected}
		results = append(results, result)
		if validate != nil {
			if err := validate(index, result); err != nil {
				failedIndex, failure = index, err
				break
			}
		}
		if err := ctx.Err(); err != nil {
			failedIndex, failure = index, err
			break
		}
	}

	if failure == nil {
		if _, err := c.mysqlConn.ExecContext(ctx, "COMMIT"); err != nil {
			commitErr := fmt.Errorf("dbclient: MySQL commit transaction: %w", err)
			if rollbackErr := c.rollbackMySQLTransaction(); rollbackErr != nil {
				commitErr = errors.Join(commitErr, rollbackErr)
			}
			if mysqlConnectionUnusable(ctx, err) {
				if resetErr := c.discardMySQLConnection(); resetErr != nil {
					commitErr = errors.Join(commitErr, fmt.Errorf("dbclient: reset MySQL connection after commit failure: %w", resetErr))
				}
			}
			return nil, commitErr
		}
		return results, nil
	}

	rollbackErr := c.rollbackMySQLTransaction()
	if rollbackErr != nil {
		if resetErr := c.discardMySQLConnection(); resetErr != nil {
			failure = errors.Join(failure, fmt.Errorf("dbclient: reset MySQL connection after rollback failure: %w", resetErr))
		}
		return nil, &StatementError{Index: failedIndex, Err: errors.Join(failure, rollbackErr)}
	}
	return nil, &StatementError{Index: failedIndex, Err: failure, RolledBack: true}
}

func (c *Client) rollbackMySQLTransaction() error {
	if c.mysqlConn == nil {
		return errors.New("dbclient: MySQL rollback without a connection")
	}
	timeout := c.timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if _, err := c.mysqlConn.ExecContext(ctx, "ROLLBACK"); err != nil {
		return fmt.Errorf("dbclient: MySQL rollback transaction: %w", err)
	}
	return nil
}
