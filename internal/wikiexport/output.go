package wikiexport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"repo-wiki/internal/security"
)

type manifest struct {
	progress   []byte
	SourceMode bool              `json:"source_mode,omitempty"`
	Version    int               `json:"version"`
	Inputs     map[string]string `json:"sources"`
	Outputs    map[string]string `json:"outputs"`
	lines      map[string]int
	Drafts     map[string]Draft `json:"drafts,omitempty"`
}

const inventory = "manifest.json"

var managed = regexp.MustCompile(`^(?:README\.md|graph\.json|zh/content/(?:项目概述/overview|核心功能模块/m-[0-9a-f]{16})\.md|knowledge/zh/(?:依赖管理\.md|_index\.yaml|m-[0-9a-f]{16}/(?:_module\.yaml|(?:概述|架构设计|技术栈|编码规范)\.md)))$`)
var manual = regexp.MustCompile(`(?s)<!-- human-edited: start id="[a-zA-Z0-9_.-]+" -->.*?<!-- human-edited: end -->`)

var errOutput = errors.New("Wiki 输出路径不安全或无法读写")

// 拒绝仓库内的链接别名，防止既有目录把写入引向其他受保护文件。
func safeTarget(root, rel string) (string, error) {
	target, err := security.ResolveForWrite(root, filepath.FromSlash(rel))
	if err != nil {
		return "", errOutput
	}
	for cur := target; cur != root; cur = filepath.Dir(cur) {
		if cur == filepath.Dir(cur) {
			return "", errOutput
		}
		st, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || st.Mode()&os.ModeSymlink != 0 {
			return "", errOutput
		}
		if cur == target && !st.IsDir() && !st.Mode().IsRegular() {
			return "", errOutput
		}
	}
	return target, nil
}

func read(root, name string) ([]byte, error) {
	file, err := safeTarget(root, name)
	if err != nil {
		return nil, err
	}
	_, err = os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	checked, err := security.ResolveInside(root, filepath.FromSlash(name))
	if err != nil {
		return nil, errOutput
	}
	data, err := os.ReadFile(checked)
	if err != nil {
		return nil, errOutput
	}
	return data, nil
}

func previous(root string) (manifest, error) {
	var old manifest
	b, err := read(root, inventory)
	if err != nil || b == nil {
		return old, err
	}
	if json.Unmarshal(b, &old) != nil || old.Version != 1 || old.Outputs == nil {
		return old, errors.New("Wiki 清单损坏或版本不兼容")
	}
	for name := range old.Outputs {
		if !managed.MatchString(name) {
			return old, errOutput
		}
	}
	return old, nil
}

func splitManual(data []byte) ([]byte, []byte) {
	if !bytes.Contains(data, []byte("<!-- human-edited:")) {
		return data, nil
	}
	parts := manual.FindAll(data, -1)
	if len(parts) == 0 {
		return data, nil
	}
	base := manual.ReplaceAll(data, nil)
	return append(bytes.TrimRight(base, "\r\n"), '\n'), bytes.Join(parts, []byte("\n\n"))
}

type change struct {
	name      string
	body, was []byte
	archive   string
}

// 先预检所有文件。清单之外或手工改过的内容不会被接管，旧生成物移入归档。
func (out bundle) changes(root string, old, next manifest, r *Result) ([]change, error) {
	names := maps.Clone(next.Outputs)
	maps.Copy(names, old.Outputs)
	var edits []change
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if !managed.MatchString(name) {
			return nil, errOutput
		}
		was, err := read(root, name)
		if err != nil {
			return nil, err
		}
		body, present := out[name]
		base, human := was, []byte(nil)
		if strings.HasSuffix(name, ".md") {
			base, human = splitManual(was)
			if present && len(human) > 0 && !validRefs(human, next.lines) {
				return nil, fmt.Errorf("人工区块包含失效引用：%s", name)
			}
		}
		if present && bytes.Equal(base, body) {
			r.Unchanged++
			continue
		}
		if was != nil && old.Outputs[name] != digest(base) {
			return nil, fmt.Errorf("检测到手工修改，保留原文件：%s", name)
		}
		edit := change{name: name, body: body, was: was}
		if !present {
			if was == nil {
				continue
			}
			edit.archive = path.Join(".archive", digest(was), name)
			r.Archived++
		} else {
			if len(human) > 0 {
				edit.body = append(append(bytes.Clone(body), '\n'), append(human, '\n')...)
			}
			r.Written++
		}
		edits = append(edits, edit)
	}
	return edits, nil
}

func (out bundle) publish(root string, old, next manifest, r *Result, check bool) error {
	next.Outputs = map[string]string{}
	for name, b := range out {
		if strings.HasSuffix(name, ".md") && !validRefs(b, next.lines) {
			return fmt.Errorf("文件引用无效：%s", name)
		}
		next.Outputs[name] = digest(b)
	}
	edits, err := out.changes(root, old, next, r)
	if err != nil {
		return err
	}
	data, err := json.Marshal(next)
	if err != nil {
		return errOutput
	}
	was, err := read(root, inventory)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, was) {
		edits = append(edits, change{name: inventory, body: data, was: was})
	}
	if check && len(edits) != 0 {
		return errors.New("Wiki 清单、源码或产物已变化，请重新构建")
	}
	for _, edit := range edits {
		if err := edit.apply(root); err != nil {
			return err
		}
	}
	return nil
}

func (e change) apply(root string) error {
	now, err := read(root, e.name)
	if err != nil || !bytes.Equal(now, e.was) || (now == nil) != (e.was == nil) {
		return errors.New("生成期间文件发生变化，请重新检查")
	}
	target, err := safeTarget(root, e.name)
	if err != nil {
		return err
	}
	if e.archive != "" {
		dst, err := safeTarget(root, e.archive)
		if err != nil || os.MkdirAll(filepath.Dir(dst), 0700) != nil {
			return errOutput
		}
		if _, err = os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
			dst += "." + digest([]byte(fmt.Sprint(os.Getpid())))[:8]
			if _, err = os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
				return errOutput
			}
		}
		if os.Rename(target, dst) != nil {
			return errOutput
		}
		return nil
	}
	dir := filepath.Dir(target)
	if os.MkdirAll(dir, 0700) != nil {
		return errOutput
	}
	f, err := os.CreateTemp(dir, ".tmp-wiki-*")
	if err != nil {
		return errOutput
	}
	defer os.Remove(f.Name())
	_, err = f.Write(e.body)
	if f.Close() != nil || err != nil || os.Rename(f.Name(), target) != nil {
		return errOutput
	}
	return nil
}
