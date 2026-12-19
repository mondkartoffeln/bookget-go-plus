package app

import (
	"bookget/config"
	"bookget/pkg/bookdir"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func newNLCDebugServer(t *testing.T, failFirstPermanently bool) (*httptest.Server, func(string) int) {
	t.Helper()
	var mu sync.Mutex
	pdfCalls := make(map[string]int)
	mux := http.NewServeMux()
	mux.HandleFunc("/detail", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<input id="title" value="测试集">
<div id="multiple">
<a class="a1" href="/OutOpenBook/OpenObjectBook?aid=1&bid=1.0">第一册</a>
<a class="a1" href="/OutOpenBook/OpenObjectBook?aid=1&bid=2.0">第二册</a>
</div><div id="catalogDiv"></div>`)
	})
	mux.HandleFunc("/OutOpenBook/OpenObjectBook", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><iframe tokenKey="TOKEN123" timeKey="123456" timeFlag="654321"></iframe></html>`)
	})
	mux.HandleFunc("/menhu/OutOpenBook/getReaderNew", func(w http.ResponseWriter, r *http.Request) {
		bid := r.URL.Query().Get("bid")
		mu.Lock()
		pdfCalls[bid]++
		call := pdfCalls[bid]
		mu.Unlock()
		if bid == "1.0" && (failFirstPermanently || call == 1) {
			http.Error(w, "temporary upstream failure", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		// Minimal PDF accepted by safefile: %PDF header and %%EOF in the tail.
		fmt.Fprintf(w, "%%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%s\n%%%%EOF\n", bid)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	calls := func(bid string) int {
		mu.Lock()
		defer mu.Unlock()
		return pdfCalls[bid]
	}
	return server, calls
}

func prepareNLCTest(t *testing.T) string {
	t.Helper()
	old := config.Conf
	t.Cleanup(func() { config.Conf = old })
	root := t.TempDir()
	config.Conf.Directory = root
	config.Conf.Sleep = 0
	config.Conf.Retries = 2
	config.Conf.Timeout = 30
	config.Conf.NonInteractive = true
	config.Conf.Name = ""
	config.Conf.UserAgent = "bookget-test"
	config.Conf.CookieFile = ""
	config.Conf.HeaderFile = ""
	config.Conf.Volume = ""
	config.Conf.VolStart, config.Conf.VolEnd = 0, 0
	if err := bookdir.Init(root, filepath.Join(t.TempDir(), "folders.json")); err != nil {
		t.Fatal(err)
	}
	return root
}

func nlcFromDetail(t *testing.T, detailURL string) *ChinaNlc {
	t.Helper()
	u, err := url.Parse(detailURL)
	if err != nil {
		t.Fatal(err)
	}
	r := NewChinaNlc()
	r.rawUrl = detailURL
	r.parsedUrl = u
	r.bookId = "unit-test"
	return r
}

func TestNlcVolumeTransientFailureIsRetried(t *testing.T) {
	root := prepareNLCTest(t)
	server, calls := newNLCDebugServer(t, false)
	r := nlcFromDetail(t, server.URL+"/detail?fid=unit-test")
	if err := r.downloadForPDFs(); err != nil {
		t.Fatalf("transient first-volume failure should be retried: %v", err)
	}
	for _, ordinal := range []string{"001", "002"} {
		path := filepath.Join(root, "测试集", "测试集.卷"+ordinal+".pdf")
		if data, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(data), "%PDF-") {
			t.Fatalf("volume %s missing or invalid: err=%v data=%q", ordinal, err, data)
		}
	}
	if got := calls("1.0"); got != 2 {
		t.Fatalf("first volume calls = %d, want 2 (one failure, one retry success)", got)
	}
	if got := calls("2.0"); got != 1 {
		t.Fatalf("second volume calls = %d, want 1", got)
	}
}

func TestNlcPersistentVolumeFailureReturnsErrorAndStillKeepsOtherVolumes(t *testing.T) {
	root := prepareNLCTest(t)
	server, calls := newNLCDebugServer(t, true)
	r := nlcFromDetail(t, server.URL+"/detail?fid=unit-test")
	err := r.downloadForPDFs()
	if err == nil {
		t.Fatal("persistent first-volume failure must not be reported as success")
	}
	if !strings.Contains(err.Error(), "第 1/2 册") || !strings.Contains(err.Error(), "尝试 2 次后仍失败") {
		t.Fatalf("error lacks failed volume context/retry result: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "测试集", "测试集.卷001.pdf")); !os.IsNotExist(statErr) {
		t.Fatalf("failed volume must not leave a final PDF: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(root, "测试集", "测试集.卷001.pdf.part")); !os.IsNotExist(statErr) {
		t.Fatalf("failed volume left a .part file: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(root, "测试集", "测试集.卷002.pdf")); statErr != nil {
		t.Fatalf("other volumes should still be saved: %v", statErr)
	}
	if got := calls("1.0"); got != 2 {
		t.Fatalf("first volume calls = %d, want 2 retry attempts", got)
	}
}

func TestNlcNoVolumeLinksIsAnErrorNotSuccess(t *testing.T) {
	prepareNLCTest(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div id="multiple"></div><div id="catalogDiv"></div>`)
	}))
	t.Cleanup(server.Close)
	r := nlcFromDetail(t, server.URL+"/detail?fid=unit-test")
	err := r.downloadForPDFs()
	if err == nil || !strings.Contains(err.Error(), "没有解析到可下载的册链接") {
		t.Fatalf("empty volume list should fail loudly, got %v", err)
	}
}
