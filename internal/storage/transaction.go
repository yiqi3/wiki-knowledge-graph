package storage

import "database/sql"

type executor interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

// Transaction 只给回调传入事务视图，其他协程继续使用原连接池。
// 内层写操作复用当前事务，避免单连接库因再次申请连接而阻塞。
func (s *Store) Transaction(fn func(*Store) error) error {
	return s.write(func(tx *sql.Tx) error {
		return fn(&Store{db: tx, projectID: s.projectID})
	})
}

func (s *Store) write(fn func(*sql.Tx) error) error {
	if tx, ok := s.db.(*sql.Tx); ok {
		return fn(tx)
	}
	tx, err := s.pool.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
