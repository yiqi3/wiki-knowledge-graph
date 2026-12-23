# scripts 说明

- `build-bundle.sh`：交叉编译并生成仓库根的 `repo-wiki.bundle`（忽略提交）。
  - 依赖 Go 与 Zig（`ZIG=/path/to/zig`，默认查找 /tmp/zig-0.14.1/zig）；离线默认 `GOMODCACHE=/tmp/rw-probe/gomod`。
  - 目标：linux-amd64（`x86_64-linux-musl`，静态）、windows-amd64（`x86_64-windows-gnu`）。
  - 中间产物与 Zig 缓存放 `.bundle-cache/`（忽略提交）；源码未变时跳过重编。
  - 校验清单输出到 `.bundle-cache/repo-wiki.bundle.sha256`。

- `check-kb-sync.sh`：知识库增量同步闸门，检查受影响卡片同轮更新、新源码有卡片覆盖、行号未越界、已有卡片不纯追加。
- `check-graph-usage.sh`：图谱影响面证据闸门。`kb_graph`/`kb_changes` 把调用摘要写入 `.git/repo-wiki/graph-usage.jsonl`；脚本按 git diff 行号与 `wiki/project.db` 中已存在符号区间求交，只对代码文件里改动已有函数/方法/类的改动要求 `kb_graph impact`（按符号名）与改符号文件的 `kb_changes impact` 证据，新增文件、测试、文档配置、纯注释与空白/字符串变化豁免；证据文件不存在时跳过。

## 单文件包格式（repo-wiki.bundle）

- 头部固定 4096 字节文本区（空格填充），每行：`名称 offset length gzip_sha256 binary_size binary_sha256`。
  - `offset` 从数据区（第 4096 字节之后）起算；`length` 为该平台 gzip 数据长度。
- 数据区按头部顺序拼接各平台 gzip 压缩后的可执行文件（`gzip -n`）。
- 平台名：`linux-amd64`、`windows-amd64`。
- `run.sh` 用 `tail -c`/`head -c` + `gzip -dc` + `sha256sum` 解包校验；
  `run.bat` 用内联 PowerShell 读取字节、校验并解压到 `.repo-wiki-runtime\\windows-amd64\\repo-wiki.exe`。
