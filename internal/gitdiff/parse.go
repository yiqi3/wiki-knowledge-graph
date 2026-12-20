package gitdiff

import (
	"bytes"
	"errors"
	"fmt"
	"sort"

	"repo-wiki/internal/model"
)

func statusFromCode(code byte) (string, bool) {
	switch code {
	case 'A', 'C':
		return StatusAdded, true
	case 'D':
		return StatusDeleted, true
	case 'R':
		return StatusRenamed, true
	case 'M', 'T', 'U':
		return StatusModified, true
	default:
		return "", false
	}
}

// parsePorcelainStatus 解析 -z 输出：记录以 NUL 分隔，重命名记录在路径后再跟一个原路径。
func parsePorcelainStatus(out []byte) ([]model.Change, error) {
	fields := bytes.Split(out, []byte{0})
	changes := make([]model.Change, 0, len(fields))
	for i := 0; i < len(fields); i++ {
		rec := fields[i]
		if len(rec) == 0 {
			continue
		}
		if len(rec) < 4 || rec[2] != ' ' {
			return nil, errors.New("解析 git status 输出失败")
		}
		x, y := rec[0], rec[1]
		path := string(rec[3:])
		if x == '?' && y == '?' {
			changes = append(changes, model.Change{Path: path, Status: StatusAdded})
			continue
		}
		if x == '!' && y == '!' {
			continue
		}
		if x == 'R' || x == 'C' {
			i++
			if i >= len(fields) || len(fields[i]) == 0 {
				return nil, errors.New("解析 git status 重命名记录失败")
			}
			if x == 'R' {
				changes = append(changes, model.Change{Path: path, OldPath: string(fields[i]), Status: StatusRenamed, Staged: true})
			} else {
				// 复制不是重命名，原路径仍存在，不能填 OldPath。
				changes = append(changes, model.Change{Path: path, Status: StatusAdded, Staged: true})
			}
			if y != ' ' && y != '?' {
				status, ok := statusFromCode(y)
				if !ok {
					return nil, fmt.Errorf("未知的 git 变更状态: %q", y)
				}
				changes = append(changes, model.Change{Path: path, Status: status})
			}
			continue
		}
		if x != ' ' && x != '?' {
			status, ok := statusFromCode(x)
			if !ok {
				return nil, fmt.Errorf("未知的 git 变更状态: %q", x)
			}
			changes = append(changes, model.Change{Path: path, Status: status, Staged: true})
		}
		if y != ' ' && y != '?' {
			status, ok := statusFromCode(y)
			if !ok {
				return nil, fmt.Errorf("未知的 git 变更状态: %q", y)
			}
			changes = append(changes, model.Change{Path: path, Status: status})
		}
	}
	return changes, nil
}

// parseNameStatus 解析 -z 输出：每条形如 状态\0路径\0，重命名/复制在路径后多一个字段。
func parseNameStatus(out []byte) ([]model.Change, error) {
	fields := bytes.Split(out, []byte{0})
	changes := make([]model.Change, 0, len(fields)/2)
	for i := 0; i < len(fields); {
		if len(fields[i]) == 0 {
			i++
			continue
		}
		code := fields[i][0]
		i++
		if i >= len(fields) {
			return nil, errors.New("解析 git diff 输出失败")
		}
		first := string(fields[i])
		i++
		switch code {
		case 'R', 'C':
			if i >= len(fields) {
				return nil, errors.New("解析 git diff 重命名记录失败")
			}
			second := string(fields[i])
			i++
			if code == 'R' {
				changes = append(changes, model.Change{Path: second, OldPath: first, Status: StatusRenamed})
			} else {
				// 复制不是重命名，原路径仍存在，不能填 OldPath。
				changes = append(changes, model.Change{Path: second, Status: StatusAdded})
			}
		default:
			status, ok := statusFromCode(code)
			if !ok {
				return nil, fmt.Errorf("未知的 git 变更状态: %q", code)
			}
			changes = append(changes, model.Change{Path: first, Status: status})
		}
	}
	return changes, nil
}

// sortChanges 按路径、原路径、暂存状态、状态排序，保证多次调用返回顺序一致。
func sortChanges(changes []model.Change) {
	sort.Slice(changes, func(i, j int) bool {
		a, b := changes[i], changes[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.OldPath != b.OldPath {
			return a.OldPath < b.OldPath
		}
		if a.Staged != b.Staged {
			return !a.Staged
		}
		return a.Status < b.Status
	})
}
