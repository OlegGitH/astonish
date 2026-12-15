package entstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestPGAppStateExecInsertRunsOnce(t *testing.T) {
	tests := []struct {
		name          string
		sql           string
		ids           []driver.Value // ids returned by RETURNING id; one per row written
		returningErr  error          // error raised for the RETURNING attempt
		errRan        bool           // whether returningErr is raised after rows were written
		wantRows      int64
		wantLastID    int64
		wantErr       bool
		wantWritten   int
		wantPlainExec int
	}{
		{
			name:        "text id",
			sql:         "INSERT INTO items (id, v) VALUES ($1, $2)",
			ids:         []driver.Value{"a1"},
			wantRows:    1,
			wantWritten: 1,
		},
		{
			name:        "uuid id",
			sql:         "INSERT INTO items (id, v) VALUES ($1, $2)",
			ids:         []driver.Value{[]byte{0x8f, 0x1c, 0x2e, 0x4a}},
			wantRows:    1,
			wantWritten: 1,
		},
		{
			name:        "integer id",
			sql:         "INSERT INTO items (v) VALUES ($1)",
			ids:         []driver.Value{int64(42)},
			wantRows:    1,
			wantLastID:  42,
			wantWritten: 1,
		},
		{
			name:        "multi-row insert",
			sql:         "INSERT INTO items (v) VALUES (1), (2)",
			ids:         []driver.Value{int64(7), int64(8)},
			wantRows:    2,
			wantLastID:  8,
			wantWritten: 2,
		},
		{
			name:          "table without id column falls back once",
			sql:           "INSERT INTO log (msg) VALUES ($1)",
			returningErr:  &pgconn.PgError{Code: "42703", Message: `column "id" does not exist`},
			wantRows:      1,
			wantWritten:   1,
			wantPlainExec: 1,
		},
		{
			name:          "trailing semicolon falls back once",
			sql:           "INSERT INTO items (v) VALUES (1);",
			returningErr:  &pgconn.PgError{Code: "42601", Message: "cannot insert multiple commands into a prepared statement"},
			wantRows:      1,
			wantWritten:   1,
			wantPlainExec: 1,
		},
		{
			name:         "constraint violation is not retried",
			sql:          "INSERT INTO items (id) VALUES ($1)",
			returningErr: &pgconn.PgError{Code: "23505", Message: "duplicate key value violates unique constraint"},
			wantErr:      true,
		},
		{
			name:         "error after rows were written is not retried",
			sql:          "INSERT INTO items (v) VALUES (1), (2)",
			ids:          []driver.Value{int64(1)},
			returningErr: errors.New("connection reset"),
			errRan:       true,
			wantRows:     1,
			wantLastID:   1,
			wantErr:      true,
			wantWritten:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeAppStateDB{ids: tt.ids, returningErr: tt.returningErr, errAfterRows: tt.errRan}
			sqlDB := sql.OpenDB(db)
			t.Cleanup(func() { _ = sqlDB.Close() })
			s := &pgAppStateSQLStore{db: sqlDB, teamSchema: "team_t"}

			rows, lastID, err := s.Exec(context.Background(), "notes", tt.sql, "a1", 1)

			if (err != nil) != tt.wantErr {
				t.Fatalf("Exec error = %v, wantErr %v", err, tt.wantErr)
			}
			if rows != tt.wantRows || lastID != tt.wantLastID {
				t.Errorf("Exec = (%d, %d), want (%d, %d)", rows, lastID, tt.wantRows, tt.wantLastID)
			}
			if got := db.written(); got != tt.wantWritten {
				t.Errorf("rows written = %d, want %d (statement must reach the database at most once)", got, tt.wantWritten)
			}
			if got := db.plainExecs(); got != tt.wantPlainExec {
				t.Errorf("plain INSERT executions = %d, want %d", got, tt.wantPlainExec)
			}
		})
	}
}

// fakeAppStateDB is a database/sql connector that stands in for PostgreSQL in
// pgAppStateSQLStore tests. It records how many rows INSERT statements write,
// answers "RETURNING id" queries with the configured ids, and can reject the
// RETURNING attempt with a configured error, either before execution
// (nothing written) or after some rows were written.
type fakeAppStateDB struct {
	ids          []driver.Value
	returningErr error
	errAfterRows bool

	mu          sync.Mutex
	rowsWritten int
	plainExec   int
}

func (d *fakeAppStateDB) Connect(context.Context) (driver.Conn, error) {
	return &fakeAppStateConn{db: d}, nil
}
func (d *fakeAppStateDB) Driver() driver.Driver { return fakeAppStateDriver{} }

func (d *fakeAppStateDB) written() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.rowsWritten
}

func (d *fakeAppStateDB) plainExecs() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.plainExec
}

type fakeAppStateDriver struct{}

func (fakeAppStateDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("fakeAppStateDriver: use sql.OpenDB with a connector")
}

type fakeAppStateConn struct{ db *fakeAppStateDB }

func (c *fakeAppStateConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("fakeAppStateConn: prepared statements are not supported")
}
func (c *fakeAppStateConn) Close() error { return nil }
func (c *fakeAppStateConn) Begin() (driver.Tx, error) {
	return nil, errors.New("fakeAppStateConn: no transactions")
}

func (c *fakeAppStateConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	upper := strings.ToUpper(strings.TrimSpace(query))
	switch {
	case strings.HasPrefix(upper, "CREATE SCHEMA"), strings.HasPrefix(upper, "SET "), strings.HasPrefix(upper, "RESET "):
		return driver.RowsAffected(0), nil
	case strings.HasPrefix(upper, "INSERT"):
		c.db.mu.Lock()
		defer c.db.mu.Unlock()
		c.db.plainExec++
		c.db.rowsWritten++
		return driver.RowsAffected(1), nil
	default:
		return nil, errors.New("fakeAppStateConn: unexpected exec: " + query)
	}
}

func (c *fakeAppStateConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if !strings.HasSuffix(query, "RETURNING id") {
		return nil, errors.New("fakeAppStateConn: unexpected query: " + query)
	}
	c.db.mu.Lock()
	defer c.db.mu.Unlock()
	if c.db.returningErr != nil && !c.db.errAfterRows {
		return nil, c.db.returningErr // rejected before execution: nothing written
	}
	c.db.rowsWritten += len(c.db.ids)
	return &fakeAppStateRows{ids: c.db.ids, err: c.db.returningErr}, nil
}

type fakeAppStateRows struct {
	ids []driver.Value
	err error
	i   int
}

func (r *fakeAppStateRows) Columns() []string { return []string{"id"} }
func (r *fakeAppStateRows) Close() error      { return nil }

func (r *fakeAppStateRows) Next(dest []driver.Value) error {
	if r.i >= len(r.ids) {
		if r.err != nil {
			return r.err
		}
		return io.EOF
	}
	dest[0] = r.ids[r.i]
	r.i++
	return nil
}
