package dbclient

import (
	"errors"
	"strings"

	mysqldriver "github.com/go-sql-driver/mysql"
)

func IsPermissionError(err error) bool {
	if err == nil {
		return false
	}
	var mysqlErr *mysqldriver.MySQLError
	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1044, 1045, 1142, 1143, 1227:
			return true
		}
	}
	message := strings.ToUpper(err.Error())
	return strings.Contains(message, "NOPERM") || strings.Contains(message, "NOAUTH")
}
