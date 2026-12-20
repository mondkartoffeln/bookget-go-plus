package webui

import (
	"strings"
	"testing"
)

func TestManualShutdownKeepsPollingSoTheSamePageCanRecover(t *testing.T) {
	jsBytes, err := webAssets.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)
	for _, want := range []string{
		`if (app.polling) return;`,
		`window.setTimeout(poll, app.server && app.server.running > 0 ? 700 : 1900);`,
		`if (app.shutdownPending && app.shutdownObserved) {`,
		`app.shutdownPending = true;`,
		`再次点击 Bookget 图标后，这个页面会自动恢复`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("manual shutdown does not keep polling for reconnect; missing %q", want)
		}
	}
	for _, old := range []string{
		`app.shutdown = true;`,
		`window.setTimeout(() => window.close(), 250);`,
		`if (app.polling || app.shutdown) return;`,
		`if (!app.shutdown) window.setTimeout(poll,`,
	} {
		if strings.Contains(js, old) {
			t.Fatalf("old stop-polling-on-shutdown behavior remains: %q", old)
		}
	}
	htmlBytes, err := webAssets.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(htmlBytes), "点击任务栏或桌面上的程序图标即可恢复") {
		t.Fatal("offline banner should mention taskbar/desktop icon recovery")
	}
}
