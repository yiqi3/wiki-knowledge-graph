package storage

import (
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"

	"repo-wiki/internal/usage"
)

func createTaskUsage(tx *sql.Tx) error {
	_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS task_usage(
        task_key TEXT PRIMARY KEY NOT NULL,
        used_context INTEGER NOT NULL CHECK(used_context IN (0,1)),
        source_search INTEGER NOT NULL CHECK(source_search IN (0,1)),
        gap_found INTEGER NOT NULL CHECK(gap_found IN (0,1)),
        CHECK(gap_found=0 OR (used_context=1 AND source_search=1)))`)
	return err
}

var ErrTaskConflict = errors.New("同一任务已记录不同的搜索行为，请核对任务标识和三项标记")

// 原始任务名不入库。按项目隔离摘要，避免不同项目的同名任务在合并报表时相互覆盖。
func (s *Store) RecordTaskUsage(record usage.Record) (bool, error) {
	if err := record.Validate(); err != nil {
		return false, err
	}
	s = s.Shared()
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(s.projectID+"\x00"+record.ID)))
	inserted := false
	err := s.write(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO task_usage(task_key,used_context,source_search,gap_found) VALUES(?,?,?,?)
            ON CONFLICT(task_key) DO NOTHING`, key, record.Context, record.Searched, record.Gap)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n > 0 {
			inserted = true
			return nil
		}
		old := usage.Record{ID: record.ID}
		if err := tx.QueryRow(`SELECT used_context,source_search,gap_found FROM task_usage WHERE task_key=?`, key).Scan(&old.Context, &old.Searched, &old.Gap); err != nil {
			return err
		}
		if old != record {
			return ErrTaskConflict
		}
		return nil
	})
	return inserted && err == nil, err
}

// 没有上报时用空值区分未知与实测的零。
func (s *Store) TaskUsage() (*usage.Summary, error) {
	var m usage.Summary
	err := s.Shared().db.QueryRow(`SELECT count(*),coalesce(sum(used_context),0),coalesce(sum(source_search),0),
        coalesce(sum(gap_found),0),coalesce(sum(used_context*(1-source_search)),0) FROM task_usage`).
		Scan(&m.Total, &m.Context, &m.Searched, &m.Gaps, &m.ContextOnly)
	if err != nil || m.Total == 0 {
		return nil, err
	}
	m.Calculate()
	return &m, nil
}

func (s *Store) ExportTaskUsage(w io.Writer) error {
	rows, err := s.Shared().db.Query(`SELECT task_key,used_context,source_search,gap_found FROM task_usage ORDER BY task_key`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := csv.NewWriter(w)
	if err := out.Write(usage.Header()); err != nil {
		return err
	}
	for rows.Next() {
		var key string
		var used, search, gap int
		if err := rows.Scan(&key, &used, &search, &gap); err != nil {
			return err
		}
		if err := out.Write([]string{key, strconv.Itoa(used), strconv.Itoa(search), strconv.Itoa(gap)}); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}
