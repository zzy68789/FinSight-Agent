// FinSight 默认只编译 API。使用 ui 构建标记可同时提供 React 静态资源。
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/zzy68789/FinSight-Agent/go/internal/agent"
	"github.com/zzy68789/FinSight-Agent/go/internal/api"
	"github.com/zzy68789/FinSight-Agent/go/internal/choice"
	"github.com/zzy68789/FinSight-Agent/go/internal/db"
	"github.com/zzy68789/FinSight-Agent/go/internal/document"
	"github.com/zzy68789/FinSight-Agent/go/internal/filing"
)

var assets fs.FS

func main() {
	if len(os.Args) == 4 && os.Args[1] == "pdf-worker" {
		n, _ := strconv.Atoi(os.Args[2])
		if document.Worker(os.Stdin, os.Stdout, n, os.Args[3]) != nil {
			os.Exit(1)
		}
		return
	}
	if err := start(); err != nil {
		log.Fatal(err)
	}
}

func address() string {
	if addr := os.Getenv("FINSIGHT_ADDR"); addr != "" {
		return addr
	}
	return "127.0.0.1:8080"
}
func isReady() error {
	_, port, err := net.SplitHostPort(address())
	if err != nil {
		return errors.New("监听地址错误")
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + "/readyz")
	if err != nil {
		return errors.New("无法访问本地就绪检查")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errors.New("数据库尚未就绪")
	}
	return nil
}

// start 区分离线子命令和常驻服务，先检查配置与数据库再接受请求。
func start() error {
	if len(os.Args) == 3 && os.Args[1] == "prepare-pdf" {
		if document.Prepare(os.Args[2]) != nil {
			return errors.New("PDF 解析器预编译失败，请检查目录权限与可用内存")
		}
		return nil
	}
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		return isReady()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := db.Env()
	if err != nil {
		return err
	}
	initCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	pool, err := db.Open(initCtx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = db.Migrate(initCtx, pool); err != nil {
		return err
	}
	cancel()
	if len(os.Args) == 2 && os.Args[1] == "migrate" {
		return nil
	}
	if len(os.Args) == 3 && (os.Args[1] == "create-admin" || os.Args[1] == "create-user") {
		pass, err := io.ReadAll(io.LimitReader(os.Stdin, 76))
		if err != nil {
			return errors.New("请通过标准输入传入密码")
		}
		id, err := api.CreateUser(ctx, pool, os.Args[2], strings.TrimRight(string(pass), "\r\n"), "", os.Args[1] == "create-admin")
		if err != nil {
			return errors.New("创建失败，请检查用户名是否可用，密码需至少 8 个字符且最多 72 字节")
		}
		fmt.Printf("账号已创建，编号 %d\n", id)
		return nil
	}
	if len(os.Args) != 1 {
		return errors.New("可用命令为 migrate、healthcheck、create-admin、create-user、prepare-pdf")
	}
	catalog, err := filing.Load()
	if err != nil {
		return err
	}
	model, err := choice.New(os.Getenv("FINSIGHT_MODEL_URL"), os.Getenv("FINSIGHT_MODEL_NAME"), os.Getenv("API_KEY"))
	if err != nil {
		return err
	}
	sources := agent.NewProviders(os.Getenv("TUSHARE_API_KEY"), os.Getenv("TAVILY_API_KEY"))
	engine := agent.New(pool, catalog, model, sources)
	workers := 2
	if v := os.Getenv("FINSIGHT_WORKERS"); v != "" {
		workers, err = strconv.Atoi(v)
		if err != nil || workers < 1 || workers > 8 {
			return errors.New("FINSIGHT_WORKERS 应在 1 至 8 之间")
		}
	}
	_, _, err = net.SplitHostPort(address())
	if err != nil {
		return errors.New("FINSIGHT_ADDR 格式无效")
	}
	// 回环监听也可能经由反向代理公开，默认只允许部署者从命令行创建账号。
	registration := false
	if v := os.Getenv("FINSIGHT_REGISTRATION"); v != "" {
		registration, err = strconv.ParseBool(v)
		if err != nil {
			return errors.New("FINSIGHT_REGISTRATION 应为 true 或 false")
		}
	}
	dir := os.Getenv("FINSIGHT_CACHE")
	if dir == "" {
		dir, err = os.MkdirTemp("", "finsight-cache-")
		if err != nil {
			return errors.New("无法创建临时 PDF 编译缓存")
		}
		defer os.RemoveAll(dir)
	} else if err = os.MkdirAll(dir, 0700); err != nil {
		return errors.New("无法打开 PDF 编译缓存目录")
	}
	handler := api.New(api.Config{Engine: engine, PDF: document.New(dir), UI: assets, Registration: registration})
	srv := &http.Server{Addr: address(), Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 75 * time.Second, WriteTimeout: 160 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10, BaseContext: func(net.Listener) context.Context { return ctx }}
	ln, err := net.Listen("tcp", address())
	if err != nil {
		return errors.New("监听失败，请检查地址和端口占用")
	}
	done := make(chan struct{})
	go func() { engine.Serve(ctx, workers); close(done) }()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	log.Printf("FinSight 已就绪，地址 %s，内嵌页面 %t，开放注册 %t", ln.Addr(), assets != nil, registration)
	select {
	case <-ctx.Done():
	case err = <-serveErr:
		stop()
	}
	grace, release := context.WithTimeout(context.Background(), 8*time.Second)
	defer release()
	if e := srv.Shutdown(grace); e != nil {
		_ = srv.Close()
	}
	<-done
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
