// bookget-ui is the local web interface for the Go+ Windows downloader.
// It listens on a stable loopback port, reuses an already-running instance,
// and runs the sibling bookget executable as child processes.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"bookget/internal/webui"
)

const (
	uiVersion   = "0.1.10"
	defaultAddr = "127.0.0.1:47627"
)

// probeExistingUI returns true only when the loopback address is already
// serving this application. A second double-click then just opens a browser
// tab instead of spawning another server.
func probeExistingUI(addr string) bool {
	if strings.HasSuffix(addr, ":0") {
		return false
	}
	client := &http.Client{Timeout: 700 * time.Millisecond}
	resp, err := client.Get("http://" + addr + "/api/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var health struct {
		App string `json:"app"`
	}
	return resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&health) == nil && health.App == "bookget-ui"
}

func main() {
	addr := flag.String("addr", defaultAddr, "本机监听地址（必须是回环地址）")
	cliPath := flag.String("cli", "", "bookget CLI 的路径；默认为同目录下的 bookget.exe")
	noOpen := flag.Bool("no-open", false, "不打开浏览器，仅输出本机界面地址")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("无效的监听地址: %v", err)
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		log.Fatal("bookget-ui 只允许监听本机回环地址（127.0.0.1、::1 或 localhost）")
	}

	baseURL := "http://" + *addr + "/"
	if probeExistingUI(*addr) {
		// Already running: reuse it so there is one server, one task list.
		if *noOpen {
			fmt.Fprintln(os.Stderr, "BOOKGET_UI_URL="+baseURL)
		} else if err := webui.OpenURL(baseURL); err != nil {
			fmt.Fprintln(os.Stderr, "无法自动打开浏览器，请访问:", baseURL)
		}
		return
	}

	srv, err := webui.New(webui.Options{CLIPath: *cliPath, Version: uiVersion})
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		// A different program happened to occupy the stable port. Do not make
		// the whole UI unusable: fall back to a free loopback port for this run.
		if *addr == defaultAddr {
			ln, err = net.Listen("tcp", "127.0.0.1:0")
		}
		if err != nil {
			log.Fatal(err)
		}
	}
	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	uiURL := "http://" + ln.Addr().String() + "/"
	go func() {
		err := httpSrv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("界面服务已停止: %v", err)
		}
	}()

	if *noOpen {
		fmt.Fprintln(os.Stderr, "BOOKGET_UI_URL="+uiURL)
	} else {
		go func() {
			time.Sleep(250 * time.Millisecond)
			if err := webui.OpenURL(uiURL); err != nil {
				fmt.Fprintln(os.Stderr, "无法自动打开浏览器，请访问:", uiURL)
			}
		}()
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	select {
	case <-signals:
	case <-srv.ShutdownRequested():
	}
	srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}
