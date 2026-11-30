package dbclient

import (
	"errors"
	"fmt"
	"testing"

	mysqldriver "github.com/go-sql-driver/mysql"
)

func TestIsPermissionError(t *testing.T) {
	for _, number := range []uint16{1044, 1045, 1142, 1143, 1227} {
		err := &mysqldriver.MySQLError{Number: number, Message: "denied"}
		if !IsPermissionError(err) || !IsPermissionError(fmt.Errorf("connect: %w", err)) {
			t.Errorf("MySQL error %d was not recognized as a permission error", number)
		}
	}
	for _, message := range []string{"NOPERM User has no permissions", "NOAUTH Authentication required"} {
		if !IsPermissionError(errors.New(message)) {
			t.Errorf("Redis error %q was not recognized as a permission error", message)
		}
	}
	for _, err := range []error{nil, errors.New("connection refused"), &mysqldriver.MySQLError{Number: 1064, Message: "syntax error"}} {
		if IsPermissionError(err) {
			t.Errorf("non-permission error recognized: %v", err)
		}
	}
}
