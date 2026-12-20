package wikiexport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
)

const interrupted = ".ai-progress.json"

type progress struct {
	Marker string           `json:"kind"`
	Drafts map[string]Draft `json:"drafts"`
}

// 不把半成品写进已发布清单。只有显式授权的下次生成可尝试重新使用中断的结果。
func (c *catalog) authorPages(ctx context.Context, dir string, old manifest, next *manifest, o Options, r *Result) error {
	if o.Author == nil {
		return c.drafts(ctx, old, next, o, r)
	}
	data, err := read(dir, interrupted)
	if err != nil {
		return err
	}
	var saved progress
	if data != nil {
		if json.Unmarshal(data, &saved) != nil || saved.Marker != "repo-wiki-progress-v1" || saved.Drafts == nil {
			return errors.New("已保留未知的 Wiki 进度文件，请检查 .ai-progress.json")
		}
		o.pending = saved.Drafts
		next.progress = data
	}
	err = c.drafts(ctx, old, next, o, r)
	if err == nil || r.Generated == 0 && r.Checked == 0 {
		return err
	}
	body, _ := json.Marshal(progress{"repo-wiki-progress-v1", next.Drafts})
	if saveErr := (change{name: interrupted, body: body, was: data}).apply(dir); saveErr != nil {
		return errors.Join(err, errors.New("中断的模型稿件未能保存"))
	}
	return err
}

// 清理时再次核对原始内容，避免删除用户在构建期间另存的文件。
func finishProgress(dir string, initial []byte) error {
	if initial == nil {
		return nil
	}
	now, err := read(dir, interrupted)
	if err != nil || !bytes.Equal(now, initial) {
		return errOutput
	}
	file, err := safeTarget(dir, interrupted)
	if err != nil || os.Remove(file) != nil {
		return errOutput
	}
	return nil
}
