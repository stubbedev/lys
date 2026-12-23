package sqlcount

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"modernc.org/sqlite"
)

type Counter struct {
	mu       sync.Mutex
	prepared []string
	read     map[string]int
}

var registered atomic.Int64

func Register() (string, *Counter) {
	name := fmt.Sprintf("sqlite-counted-%d", registered.Add(1))
	c := &Counter{read: map[string]int{}}
	sql.Register(name, counted{Driver: &sqlite.Driver{}, c: c})
	return name, c
}

func (c *Counter) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prepared = nil
	clear(c.read)
}

func (c *Counter) Prepared() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.prepared)
}

func (c *Counter) RowsOf(table string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for query, rows := range c.read {
		if slices.Contains(strings.Fields(query), table) {
			n += rows
		}
	}
	return n
}

func (c *Counter) prepare(query string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prepared = append(c.prepared, query)
}

func (c *Counter) row(query string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.read[query]++
}

type counted struct {
	driver.Driver
	c *Counter
}

func (d counted) Open(name string) (driver.Conn, error) {
	opened, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	inner, ok := opened.(sqliteConn)
	if !ok {
		return nil, fmt.Errorf("the SQLite driver's connection %T cannot be counted", opened)
	}
	return conn{sqliteConn: inner, c: d.c}, nil
}

type sqliteConn interface {
	driver.Conn
	driver.ConnPrepareContext
	driver.ConnBeginTx
	driver.ExecerContext
	driver.QueryerContext
	driver.SessionResetter
	driver.Validator
}

type conn struct {
	sqliteConn
	c *Counter
}

func (c conn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.c.prepare(query)
	return c.sqliteConn.ExecContext(ctx, query, args)
}

func (c conn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.c.prepare(query)
	got, err := c.sqliteConn.QueryContext(ctx, query, args)
	if err != nil {
		return nil, err
	}
	return rows{Rows: got, query: query, c: c.c}, nil
}

func (c conn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	c.c.prepare(query)
	prepared, err := c.sqliteConn.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	inner, ok := prepared.(sqliteStmt)
	if !ok {
		return nil, fmt.Errorf("the SQLite driver's statement %T cannot be counted", prepared)
	}
	return stmt{sqliteStmt: inner, query: query, c: c.c}, nil
}

type sqliteStmt interface {
	driver.Stmt
	driver.StmtExecContext
	driver.StmtQueryContext
}

type stmt struct {
	sqliteStmt
	query string
	c     *Counter
}

func (s stmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	got, err := s.sqliteStmt.QueryContext(ctx, args)
	if err != nil {
		return nil, err
	}
	return rows{Rows: got, query: s.query, c: s.c}, nil
}

type rows struct {
	driver.Rows
	query string
	c     *Counter
}

func (r rows) Next(dest []driver.Value) error {
	if err := r.Rows.Next(dest); err != nil {
		return err
	}
	r.c.row(r.query)
	return nil
}
