// serve 装配 MCP 与管理页：默认 STDIO，带 -addr 时启用需鉴权的 HTTP 与网页管理。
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

	"repo-wiki/internal/config"
	"repo-wiki/internal/mcp"
	"repo-wiki/internal/web"
)

func runServe(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("serve", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	addr := fs.String("addr", "", "HTTP 监听地址；留空则使用 STDIO")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	var cfg config.Config
	var created bool
	var err error
	if *addr == "" {
		cfg, err = c.load()
	} else {
		cfg, created, err = prepareHTTPConfig(c.configPath)
	}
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
	if strings.TrimSpace(cfg.AdminToken) == "" {
		return errors.New("HTTP 模式必须配置 admin_token，禁止管理页无凭据访问")
	}
	handler, err := buildHTTPHandler(cfg)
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
	announce(stderr, deep, cfg, created)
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

// prepareHTTPConfig 读取 HTTP 配置；文件缺失时自动生成含随机令牌的配置。
func prepareHTTPConfig(path string) (config.Config, bool, error) {
	if path == "" {
		return config.Config{}, false, errors.New("HTTP 模式必须通过 -config 指定配置文件路径")
	}
	return config.Ensure(path)
}

// buildHTTPHandler 在同一端口挂载管理页与 MCP：/mcp 交给 MCP，其余交给管理页。
func buildHTTPHandler(cfg config.Config) (http.Handler, error) {
	mcpHandler, err := mcp.NewHTTPHandler(cfg)
	if err != nil {
		return nil, err
	}
	admin, err := web.NewHandler(cfg)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpLANOnly(mcpHandler))
	mux.Handle("/", admin)
	return mux, nil
}

// announce 首次启动打印访问地址与令牌；网页对所有地址开放，MCP 仅本机与局域网可用。
func announce(w io.Writer, addr string, cfg config.Config, created bool) {
	if created {
		fmt.Fprintf(w, "已生成配置文件，管理页 http://%s/admin（局域网与公网地址均可访问）\n", displayAddr(addr))
		fmt.Fprintf(w, "管理页登录令牌 admin_token: %s\n", cfg.AdminToken)
		fmt.Fprintf(w, "MCP 客户端访问令牌 auth_token: %s\n", cfg.AuthToken)
		fmt.Fprintln(w, "MCP 接口仅允许本机与局域网访问；跨公网请用反向代理访问管理页，并在代理层限制 /mcp。")
		fmt.Fprintln(w, "令牌只在此次启动显示，请妥善保存，勿泄露给他人。")
		return
	}
	fmt.Fprintf(w, "repo-wiki HTTP 已监听 %s；管理页 http://%s/admin（用配置中的 admin_token 登录）\n", addr, displayAddr(addr))
}

// displayAddr 把通配监听地址换成用户能直接打开的本机地址。
func displayAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		return "127.0.0.1:" + port
	}
	return addr
}
