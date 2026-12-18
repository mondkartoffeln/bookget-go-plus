// bookget-ui is the local web interface for the Go+ Windows downloader.
// It listens only on loopback, authorises the browser with a one-time token,
// and runs the sibling bookget executable as child processes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bookget/internal/webui"
)

const uiVersion = "0.1.0"

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "本机监听地址（必须是回环地址）")
	cliPath := flag.String("cli", "", "bookget CLI 的路径；默认为同目录下的 bookget.exe")
	noOpen := flag.Bool("no-open", false, "不打开浏览器，仅输出带令牌的本机地址")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("无效的监听地址: %v", err)
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		log.Fatal("bookget-ui 只允许监听本机回环地址（127.0.0.1、::1 或 localhost）")
	}

	srv, err := webui.New(webui.Options{CLIPath: *cliPath, Version: uiVersion})
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	uiURL := "http://" + ln.Addr().String() + "/?token=" + url.QueryEscape(srv.Token())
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
