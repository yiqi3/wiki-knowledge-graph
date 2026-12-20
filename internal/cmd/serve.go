// serve 装配 MCP 服务：默认 STDIO，带 -addr 时启用需鉴权的 HTTP。
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"repo-wiki/internal/mcp"
)

func runServe(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("serve", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	addr := fs.String("addr", "", "HTTP 监听地址；留空则使用 STDIO")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	cfg, err := c.load()
	if err != nil {
		return err
	}
	if *addr != "" {
		cfg.HTTPAddr = *addr
	}
	if *addr == "" {
		return mcp.RunStdio(ctx, cfg, c.configPath)
	}
	if strings.TrimSpace(cfg.AuthToken) == "" {
		return errors.New("HTTP 模式必须配置 auth_token，禁止默认匿名访问")
	}
	handler, err := mcp.NewHTTPHandler(cfg)
	if err != nil {
		return err
	}
	deep := *addr
	if strings.TrimSpace(deep) == "" {
		return errors.New("监听地址不能为空")
	}
	srv := &http.Server{Addr: deep, Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	ln, err := net.Listen("tcp", deep)
	if err != nil {
		return fmt.Errorf("监听失败: %w", err)
	}
	fmt.Fprintf(stderr, "repo-wiki HTTP 已监听 %s\n", deep)
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
