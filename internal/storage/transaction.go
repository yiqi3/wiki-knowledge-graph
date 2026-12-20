package storage

import (
	"context"
	"database/sql"
)

// WithContext 为本次请求绑定取消信号，不改变共享连接池的其他请求。
func (s *Store) WithContext(ctx context.Context) *Store {
	view := *s
	view.ctx = ctx
	if view.pool != nil {
		view.db = boundDB{ctx, view.pool}
	}
	return &view
}

func (s *Store) CacheNamespace() string { return s.namespace }

func (s *Store) Context() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

type executor interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

// Transaction 只给回调传入事务视图，其他协程继续使用原连接池。
// 内层写操作复用当前事务，避免单连接库因再次申请连接而阻塞。
func (s *Store) Transaction(fn func(*Store) error) error {
	return s.write(func(tx *sql.Tx) error {
		return fn(&Store{namespace: s.namespace, db: tx, projectID: s.projectID, ctx: s.Context()})
	})
}

func (s *Store) write(fn func(*sql.Tx) error) error {
	if tx, ok := s.db.(*sql.Tx); ok {
		return fn(tx)
	}
	tx, err := s.pool.BeginTx(s.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	if err := s.Context().Err(); err != nil {
		return err
	}
	return tx.Commit()
}

// 短生命周期的查询视图复用原连接池，把等待连接和 SQL 执行都绑定到请求时限。
type boundDB struct {
	ctx  context.Context
	pool *sql.DB
}

func (b boundDB) Exec(query string, args ...any) (sql.Result, error) {
	return b.pool.ExecContext(b.ctx, query, args...)
}
func (b boundDB) Query(query string, args ...any) (*sql.Rows, error) {
	return b.pool.QueryContext(b.ctx, query, args...)
}
func (b boundDB) QueryRow(query string, args ...any) *sql.Row {
	return b.pool.QueryRowContext(b.ctx, query, args...)
}
