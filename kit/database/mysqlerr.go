package database

import (
	"errors"

	"github.com/go-sql-driver/mysql"
)

const (
	mysqlDuplicateKey    = 1062
	mysqlLockWaitTimeout = 1205
	mysqlDeadlock        = 1213
)

// IsDuplicateKey reports a unique-index collision. MySQL keeps the transaction
// open after this error, unlike PostgreSQL, so the caller can read the row
// that won the race.
func IsDuplicateKey(err error) bool {
	return mysqlNumber(err) == mysqlDuplicateKey
}

// IsTransient reports a deadlock (1213) or a lock-wait timeout (1205). The
// transaction has been rolled back, so the whole unit of work can be retried.
func IsTransient(err error) bool {
	switch mysqlNumber(err) {
	case mysqlDeadlock, mysqlLockWaitTimeout:
		return true
	default:
		return false
	}
}

func mysqlNumber(err error) uint16 {
	var mysqlErr *mysql.MySQLError
	if !errors.As(err, &mysqlErr) {
		return 0
	}
	return mysqlErr.Number
}
