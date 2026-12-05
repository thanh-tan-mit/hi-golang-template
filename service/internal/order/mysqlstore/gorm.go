package mysqlstore

import (
	"database/sql"
	"fmt"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// openOn builds a GORM session on a pool or an existing transaction.
// SkipInitializeWithVersion avoids a metadata query inside the caller's transaction.
func openOn(conn gorm.ConnPool) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      conn,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		SkipDefaultTransaction: true,
		Logger:                 logger.Discard,
	})
	if err != nil {
		return nil, fmt.Errorf("gorm: %w", err)
	}
	return db, nil
}

// connPool is accepted as *sql.DB or *sql.Tx. Both implement gorm.ConnPool.
var _ gorm.ConnPool = (*sql.DB)(nil)
var _ gorm.ConnPool = (*sql.Tx)(nil)
