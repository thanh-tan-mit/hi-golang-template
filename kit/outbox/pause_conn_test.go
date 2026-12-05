//go:build integration

package outbox

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/thanh-tan-mit/hi-golang-template/kit/database"
)

// openOutboxDBAfterLock opens MySQL like openOutboxDB. afterLock runs inside a
// claim transaction that has executed FOR UPDATE SKIP LOCKED, before commit.
func openOutboxDBAfterLock(t *testing.T, afterLock func()) *sql.DB {
	t.Helper()
	if afterLock == nil {
		t.Fatal("afterLock is required")
	}
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Fatal("MYSQL_TEST_DSN is required")
	}
	checked, err := database.Open(context.Background(), database.Config{DSN: dsn})
	if err != nil {
		t.Fatal(err)
	}
	if err := checked.Close(); err != nil {
		t.Fatal(err)
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	base, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(pauseConnector{base: base, afterLock: afterLock})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	prepareOutboxDB(t, db)
	return db
}

// pauseConnector records a claim's locking read and calls afterLock from
// Commit, while the row locks are still held.
type pauseConnector struct {
	base      driver.Connector
	afterLock func()
}

func (c pauseConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &pauseConn{Conn: conn, afterLock: c.afterLock}, nil
}

func (c pauseConnector) Driver() driver.Driver { return c.base.Driver() }

type pauseConn struct {
	driver.Conn
	afterLock  func()
	lockedRead bool
}

func (c *pauseConn) markLockedRead(query string) {
	if strings.Contains(query, "FOR UPDATE SKIP LOCKED") {
		c.lockedRead = true
	}
}

func (c *pauseConn) takeLockedRead() bool {
	if !c.lockedRead {
		return false
	}
	c.lockedRead = false
	return true
}

func (c *pauseConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return pauseTx{Tx: tx, conn: c}, nil
}

func (c *pauseConn) Prepare(query string) (driver.Stmt, error) {
	stmt, err := c.Conn.Prepare(query)
	if err != nil {
		return nil, err
	}
	return &pauseStmt{Stmt: stmt, conn: c, query: query}, nil
}

func (c *pauseConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	stmt, err := c.Conn.(driver.ConnPrepareContext).PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return &pauseStmt{Stmt: stmt, conn: c, query: query}, nil
}

func (c *pauseConn) Ping(ctx context.Context) error {
	return c.Conn.(driver.Pinger).Ping(ctx)
}

func (c *pauseConn) ResetSession(ctx context.Context) error {
	c.lockedRead = false
	if reset, ok := c.Conn.(driver.SessionResetter); ok {
		return reset.ResetSession(ctx)
	}
	return nil
}

func (c *pauseConn) IsValid() bool {
	if valid, ok := c.Conn.(driver.Validator); ok {
		return valid.IsValid()
	}
	return true
}

func (c *pauseConn) CheckNamedValue(nv *driver.NamedValue) error {
	if checker, ok := c.Conn.(driver.NamedValueChecker); ok {
		return checker.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

type pauseStmt struct {
	driver.Stmt
	conn  *pauseConn
	query string
}

func (s *pauseStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := s.Stmt.(driver.StmtQueryContext).QueryContext(ctx, args)
	if err != nil {
		return nil, err
	}
	s.conn.markLockedRead(s.query)
	return rows, nil
}

func (s *pauseStmt) CheckNamedValue(nv *driver.NamedValue) error {
	if checker, ok := s.Stmt.(driver.NamedValueChecker); ok {
		return checker.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

type pauseTx struct {
	driver.Tx
	conn *pauseConn
}

func (tx pauseTx) Commit() error {
	if tx.conn.takeLockedRead() {
		tx.conn.afterLock()
	}
	return tx.Tx.Commit()
}

func (tx pauseTx) Rollback() error {
	tx.conn.lockedRead = false
	return tx.Tx.Rollback()
}

var (
	_ driver.Connector          = pauseConnector{}
	_ driver.ConnBeginTx        = (*pauseConn)(nil)
	_ driver.ConnPrepareContext = (*pauseConn)(nil)
	_ driver.Pinger             = (*pauseConn)(nil)
	_ driver.SessionResetter    = (*pauseConn)(nil)
	_ driver.Validator          = (*pauseConn)(nil)
	_ driver.NamedValueChecker  = (*pauseConn)(nil)
	_ driver.StmtQueryContext   = (*pauseStmt)(nil)
	_ driver.NamedValueChecker  = (*pauseStmt)(nil)
	_ driver.Tx                 = pauseTx{}
)
