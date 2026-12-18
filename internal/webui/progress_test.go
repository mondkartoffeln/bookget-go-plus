package webui

import "testing"

func newProgressTestTask() *task {
	return &task{TaskView: TaskView{Progress: newTaskProgress(), DisplayName: "read.nlc.cn"}}
}

func TestProgressFromVolumeLines(t *testing.T) {
	tt := newProgressTestTask()
	if applyTaskProgressLine(tt, `2026/12/18 15:11:32 Get 3/6 volume, URL: http://read.nlc.cn/OutOpenBook/OpenObjectBook?aid=892&bid=120341.0`) {
		t.Fatal("a normal volume line must remain a log line")
	}
	p := tt.Progress
	if p.Unit != "册" || p.Current != 3 || p.Total != 6 || p.Percent != 33 {
		t.Fatalf("unexpected volume progress: %+v", p)
	}
	if p.Detail != "正在下载第 3 册，共 6 册" {
		t.Fatalf("unexpected detail: %q", p.Detail)
	}
}

func TestProgressFromByteEvents(t *testing.T) {
	tt := newProgressTestTask()
	applyTaskProgressLine(tt, `2026/12/18 15:11:32 Get 2/6 volume, URL: http://example.test/book.pdf`)
	line := `BOOKGET_PROGRESS {"kind":"file","done":8000000,"total":16000000,"percent":50,"file":"墨子.卷002.pdf"}`
	if !applyTaskProgressLine(tt, line) {
		t.Fatal("machine progress must not be kept as a log line")
	}
	p := tt.Progress
	if p.Percent != 25 || p.FilePercent != 50 || p.FileName != "墨子.卷002.pdf" {
		t.Fatalf("unexpected byte progress: %+v", p)
	}
	if p.Detail != "正在下载第 2 册，共 6 册 · 当前文件 50%" {
		t.Fatalf("unexpected detail: %q", p.Detail)
	}
}

func TestProgressTitleAndCompletion(t *testing.T) {
	tt := newProgressTestTask()
	applyTaskProgressLine(tt, `2026/12/18 15:11:32 书名：墨子`)
	if tt.DisplayName != "墨子" {
		t.Fatalf("display name = %q, want 墨子", tt.DisplayName)
	}
	custom := newProgressTestTask()
	custom.Name = "我起的名字"
	custom.DisplayName = "我起的名字"
	applyTaskProgressLine(custom, `2026/12/18 15:11:32 书名：墨子`)
	if custom.DisplayName != "我起的名字" {
		t.Fatal("a user-provided title must win")
	}
	applyTaskProgressLine(tt, `2026/12/18 15:11:32 6/6 volume, 12 pages`)
	finishTaskProgress(tt, TaskCompleted)
	if tt.Progress.Percent != 100 || tt.Progress.Stage != "completed" || tt.Progress.Detail != "已完成，共 6 册已保存" {
		t.Fatalf("unexpected completion: %+v", tt.Progress)
	}
}

func TestProgressFromPages(t *testing.T) {
	tt := newProgressTestTask()
	applyTaskProgressLine(tt, `Get 4/20  http://example.test/page.jpg`)
	p := tt.Progress
	if p.Unit != "页" || p.Current != 4 || p.Total != 20 || p.Percent != 15 {
		t.Fatalf("unexpected page progress: %+v", p)
	}
}
