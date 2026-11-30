package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

// An operation store is used only inside the trusted manager. Binding the
// grant to its connections also fences callbacks which create cleanup contexts.
// Existing multi-statement repository transactions keep their original scope.
// Autocommit queries gain a short transaction containing the fence and effect.
func (r *WorkerRepository) OperationStore(ctx context.Context, g WorkerGrant) (*DevMachineRepository, func(), error) {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	var cfg *pgx.ConnConfig
	err = conn.Raw(func(raw any) error {
		c, ok := raw.(*stdlib.Conn)
		if !ok {
			return errors.New("worker operations require pgx")
		}
		cfg = c.Conn().Config().Copy()
		return nil
	})
	conn.Close()
	if err != nil {
		return nil, nil, err
	}
	// A newly leased operation may already be obsolete. Let the central
	// state machine settle that operation against this observed generation.
	// Runtime handoffs still require the stricter action-specific fence.
	var observed int64
	if err = r.db.GetContext(ctx, &observed, "SELECT generation FROM dev_machines WHERE id=$1 AND execution_target_id=$2", g.Machine, g.Target); err != nil {
		return nil, nil, err
	}
	cfg.RuntimeParams["default_transaction_isolation"] = "read committed"
	db := sqlx.NewDb(sql.OpenDB(&grantConnector{stdlib.GetConnector(*cfg), g, observed}), "pgx")
	db.SetMaxOpenConns(4)
	return &DevMachineRepository{db: db, managerTargetID: g.Target, workerMachine: &g.Machine, workerOperation: g.Operation}, func() { db.Close() }, nil
}

type grantConnector struct {
	driver.Connector
	grant      WorkerGrant
	generation int64
}

func (c *grantConnector) Connect(ctx context.Context) (driver.Conn, error) {
	raw, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &grantConnection{Conn: raw.(*stdlib.Conn), grant: c.grant, generation: c.generation}, nil
}

type grantConnection struct {
	*stdlib.Conn
	grant      WorkerGrant
	generation int64
	inTx       bool
}

// All repository calls use QueryContext, ExecContext or BeginTx. Do not
// allow a prepared statement to outlive the transaction that authorized it.
func (c *grantConnection) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements unavailable on operation store")
}
func (c *grantConnection) PrepareContext(context.Context, string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements unavailable on operation store")
}
func (c *grantConnection) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *grantConnection) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	var deadline any
	if err = c.Conn.Conn().QueryRow(ctx, workerStoreFenceSQL, append(c.grant.args(), c.generation)...).Scan(&deadline); err != nil {
		tx.Rollback()
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrWorkerFence
		}
		return nil, err
	}
	c.inTx = true
	return &grantTx{tx, c}, nil
}

type grantTx struct {
	driver.Tx
	c *grantConnection
}

func (t *grantTx) Commit() error   { t.c.inTx = false; return t.Tx.Commit() }
func (t *grantTx) Rollback() error { t.c.inTx = false; return t.Tx.Rollback() }

func (c *grantConnection) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if c.inTx {
		return c.Conn.ExecContext(ctx, q, args)
	}
	tx, err := c.BeginTx(ctx, driver.TxOptions{})
	if err != nil {
		return nil, err
	}
	result, err := c.Conn.ExecContext(ctx, q, args)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	return result, tx.Commit()
}
func (c *grantConnection) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if c.inTx {
		return c.Conn.QueryContext(ctx, q, args)
	}
	tx, err := c.BeginTx(ctx, driver.TxOptions{})
	if err != nil {
		return nil, err
	}
	rows, err := c.Conn.QueryContext(ctx, q, args)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	return &grantRows{Rows: rows, tx: tx}, nil
}

type grantRows struct {
	driver.Rows
	tx     driver.Tx
	failed bool
}

func (r *grantRows) Next(d []driver.Value) error {
	err := r.Rows.Next(d)
	if err != nil && err != io.EOF {
		r.failed = true
	}
	return err
}
func (r *grantRows) Close() error {
	err := r.Rows.Close()
	if err != nil || r.failed {
		r.tx.Rollback()
		return err
	}
	return r.tx.Commit()
}
