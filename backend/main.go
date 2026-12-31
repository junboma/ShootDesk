package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func main() {
	if e := run(); e != nil {
		log.Print("应用启动失败: ", e)
		os.Exit(1)
	}
}
func run() error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	data := flag.String("data", env("DATA_DIR", ""), "应用私有数据目录")
	socket := flag.String("socket", env("SOCKET_PATH", ""), "统一网关 Unix Socket")
	www := flag.String("www", filepath.Join(filepath.Dir(exe), "..", "www"), "前端目录")
	dev := flag.Bool("dev", false, "仅本地开发：使用回环 TCP 和本地文件访问，仍需独立账号登录")
	user := flag.String("dev-user", env("DEV_USER", "admin"), "本地文件测试身份，不作为应用登录账号")
	port := flag.String("port", env("PORT", "39270"), "开发管理端口")
	ready := flag.String("ready", env("READY_FILE", ""), "就绪标记文件")
	flag.Parse()
	if *ready != "" {
		if e = os.Remove(*ready); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	if *data == "" {
		return fmt.Errorf("缺少 DATA_DIR")
	}
	if !*dev && *socket == "" {
		return fmt.Errorf("生产环境必须使用 Unix Socket；TCP 仅供 --dev 本地开发")
	}
	if *dev && *socket != "" {
		return fmt.Errorf("--dev 不能与生产 Socket 同时使用")
	}
	if *dev && *user == "" {
		return fmt.Errorf("开发身份不能为空")
	}
	st, e := openStore(*data)
	if e != nil {
		return e
	}
	defer st.db.Close()
	if e = cleanupPrivateScratch(*data); e != nil {
		return fmt.Errorf("无法回收上次运行的私有暂存文件: %w", e)
	}
	installRoot := installationGalleryRoot()
	if e = st.applyInstallationGallery(installRoot); e != nil {
		return fmt.Errorf("应用安装配置无效: %w", e)
	}
	if _, e = os.Stat(filepath.Join(*www, "index.html")); e != nil {
		return fmt.Errorf("前端目录不可读: %w", e)
	}
	app := &App{Store: st, Images: Images{dir: filepath.Join(*data, "images")}, WWW: *www}
	defer app.Preview.jobs.close()
	defer app.Preview.videoJobs.close()
	logMediaCapabilities()
	workerContext, stopWorkers := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); app.runNotifications(workerContext) }()
	staffDone := make(chan struct{})
	go func() { defer close(staffDone); app.runStaff(workerContext) }()
	externalDone := make(chan struct{})
	go func() { defer close(externalDone); app.runStaffExternal(workerContext) }()
	defer func() { stopWorkers(); <-externalDone }()
	defer func() { stopWorkers(); <-staffDone }()
	defer func() { stopWorkers(); <-workerDone }()
	if *dev {
		app.DevUser = *user
	}
	var privateListener net.Listener
	if *dev {
		privateListener, e = net.Listen("tcp", net.JoinHostPort("127.0.0.1", *port))
	} else {
		privateListener, e = net.Listen("unix", *socket)
	}
	if e != nil {
		return e
	}
	defer privateListener.Close()
	if !*dev {
		defer os.Remove(*socket)
		// The app socket is private to the package account. A world-writable
		// socket would let any local user submit authenticated-looking requests.
		if e = os.Chmod(*socket, 0600); e != nil {
			return e
		}
	}
	makeServer := func(h http.Handler) *http.Server {
		return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 * 1024}
	}
	private := makeServer(app.private())
	errs := make(chan error, 1)
	go func() { errs <- private.Serve(privateListener) }()
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		private.Shutdown(ctx)
		private.Close()
	}
	defer cleanup()
	if *ready != "" {
		if e = os.WriteFile(*ready, []byte(strconv.Itoa(os.Getpid())), 0600); e != nil {
			return e
		}
		defer os.Remove(*ready)
	}
	if *dev {
		log.Printf("摄影档期 Go + SQLite: http://%s%s", privateListener.Addr(), prefix)
	} else {
		log.Printf("摄影档期 Go + SQLite 已启动（统一网关）")
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	select {
	case <-signals:
		return nil
	case err := <-errs:
		if err != http.ErrServerClosed {
			return err
		}
		return nil
	}
}
