package funcy

import "github.com/jackc/pgx/v5"

type errRow struct {
	err error
}

func (r errRow) Scan(...any) error {
	return r.err
}

// Query executes a SQL query and returns the resulting rows.
func (cl *Client) Query(sql string, args ...any) (pgx.Rows, error) {
	if cl == nil || cl.Conn == nil {
		return nil, ErrNoDatabase
	}
	return cl.Conn.Query(cl.ctx(), sql, args...)
}

// QueryRow executes a SQL query expected to return at most one row.
func (cl *Client) QueryRow(sql string, args ...any) pgx.Row {
	if cl == nil || cl.Conn == nil {
		return errRow{err: ErrNoDatabase}
	}
	return cl.Conn.QueryRow(cl.ctx(), sql, args...)
}
