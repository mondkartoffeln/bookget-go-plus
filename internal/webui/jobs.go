package webui

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const maxTaskLogLines = 400

type TaskStatus string

const (
	TaskRunning   TaskStatus = "running"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
	TaskStopped   TaskStatus = "stopped"
)

type TaskView struct {
	ID           string       `json:"id"`
	URL          string       `json:"url"`
	Host         string       `json:"host"`
	DisplayName  string       `json:"displayName"`
	Name         string       `json:"name"`
	Mode         string       `json:"mode"`
	DownloadDir  string       `json:"downloadDir"`
	Status       TaskStatus   `json:"status"`
	StartedAt    time.Time    `json:"startedAt"`
	FinishedAt   *time.Time   `json:"finishedAt,omitempty"`
	ExitCode     *int         `json:"exitCode,omitempty"`
	LogLineCount int          `json:"logLineCount"`
	Progress     TaskProgress `json:"progress"`
}

type TaskDetail struct {
	TaskView
	Logs []string `json:"logs"`
}

type task struct {
	TaskView
	ctx      context.Context
	cancel   context.CancelFunc
	logs     []string
	lastLog  string
	readDone chan struct{}
}

type TaskManager struct {
	mu      sync.Mutex
	cliPath string
	tasks   map[string]*task
	order   []string
}

func NewTaskManager(cliPath string) *TaskManager {
	return &TaskManager{cliPath: cliPath, tasks: make(map[string]*task)}
}

func validateDownloadURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("请先输入一个馆藏页面或清单地址")
	}
	if strings.ContainsAny(raw, "\r\n\t") || strings.Contains(raw, " ") {
		return nil, errors.New("一次只能下载一个地址，请确认地址中没有空格或换行")
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || u == nil || u.Host == "" {
		return nil, errors.New("这不像一个完整的网址，应该以 http:// 或 https:// 开头")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("只支持 http:// 或 https:// 地址")
	}
	return u, nil
}

func buildCLIArgs(rawURL, name, mode, downloadDir string) []string {
	args := []string{"--non-interactive", "--no-update-check", "--dir", downloadDir}
	if name = strings.TrimSpace(name); name != "" {
		args = append(args, "--name", name)
	}
	if mode == "iiif" {
		args = append(args, "--downloader_mode", "2", "--dzi=false")
	}
	return append(args, strings.TrimSpace(rawURL))
}

func newTaskID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

func displayNameFor(name, host string) string {
	if name = strings.TrimSpace(name); name != "" {
		return name
	}
	host = strings.TrimPrefix(host, "www.")
	if host == "" {
		return "未命名下载"
	}
	return host
}

// Start launches the existing Go+ CLI as a child process. It never invokes a
// shell: all values remain separate argv entries.
func (m *TaskManager) Start(rawURL, name, mode, downloadDir string) (TaskView, error) {
	u, err := validateDownloadURL(rawURL)
	if err != nil {
		return TaskView{}, err
	}
	if mode != "auto" && mode != "iiif" {
		return TaskView{}, errors.New("不支持的下载模式")
	}
	name = strings.TrimSpace(name)
	if len([]rune(name)) > 120 || strings.ContainsAny(name, "\r\n") {
		return TaskView{}, errors.New("书名最多 120 个字，且不能包含换行")
	}
	if strings.TrimSpace(downloadDir) == "" {
		return TaskView{}, errors.New("下载目录为空，请先在设置中指定")
	}
	if m.cliPath == "" {
		return TaskView{}, errors.New("找不到 bookget 下载引擎，请确认 bookget.exe 与界面程序在同一目录")
	}
	ctx, cancel := context.WithCancel(context.Background())
	host := strings.ToLower(u.Hostname())
	now := time.Now()
	t := &task{
		TaskView: TaskView{
			ID:          newTaskID(),
			URL:         strings.TrimSpace(rawURL),
			Host:        host,
			DisplayName: displayNameFor(name, host),
			Name:        name,
			Mode:        mode,
			DownloadDir: downloadDir,
			Status:      TaskRunning,
			StartedAt:   now,
			Progress:    newTaskProgress(),
		},
		ctx:      ctx,
		cancel:   cancel,
		readDone: make(chan struct{}),
	}

	m.mu.Lock()
	m.tasks[t.ID] = t
	m.order = append(m.order, t.ID)
	m.mu.Unlock()

	args := buildCLIArgs(rawURL, name, mode, downloadDir)
	cmd := exec.CommandContext(ctx, m.cliPath, args...)
	configureCommand(cmd)
	cmd.Env = append(os.Environ(), "BOOKGET_PROGRESS=1")
	pr, pw, err := os.Pipe()
	if err != nil {
		m.finish(t, TaskFailed, -1, err.Error())
		return m.view(t), nil
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		m.finish(t, TaskFailed, -1, err.Error())
		return m.view(t), nil
	}
	_ = pw.Close()

	go func() {
		readLogLines(pr, func(line string) { m.addLog(t, line) })
		_ = pr.Close()
		close(t.readDone)
	}()
	go func() {
		waitErr := cmd.Wait()
		<-t.readDone
		status := TaskCompleted
		code := 0
		if waitErr != nil {
			code = -1
			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				code = exitErr.ExitCode()
			}
			status = TaskFailed
		}
		if t.ctx.Err() != nil {
			status = TaskStopped
			code = -1
		}
		message := ""
		if status == TaskFailed && waitErr != nil {
			message = "下载引擎异常退出: " + waitErr.Error()
		}
		m.finish(t, status, code, message)
	}()
	return m.view(t), nil
}

func (m *TaskManager) view(t *task) TaskView {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := t.TaskView
	v.LogLineCount = len(t.logs)
	return v
}

func (m *TaskManager) addLog(t *task, line string) {
	line = strings.TrimRight(line, " ")
	if line == "" {
		return
	}
	if runes := []rune(line); len(runes) > 1200 {
		line = string(runes[:1200]) + "…"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if applyTaskProgressLine(t, line) {
		return
	}
	if line == t.lastLog {
		return
	}
	t.lastLog = line
	t.logs = append(t.logs, line)
	if len(t.logs) > maxTaskLogLines {
		t.logs = append([]string(nil), t.logs[len(t.logs)-maxTaskLogLines:]...)
	}
	t.LogLineCount = len(t.logs)
}

func (m *TaskManager) finish(t *task, status TaskStatus, code int, message string) {
	if message != "" {
		m.addLog(t, message)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.Status != TaskRunning {
		return
	}
	now := time.Now()
	t.Status = status
	t.FinishedAt = &now
	t.ExitCode = &code
	finishTaskProgress(t, status)
}

func (m *TaskManager) Snapshot() []TaskView {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TaskView, 0, len(m.order))
	for i := len(m.order) - 1; i >= 0; i-- {
		t := m.tasks[m.order[i]]
		v := t.TaskView
		v.LogLineCount = len(t.logs)
		out = append(out, v)
	}
	return out
}

func (m *TaskManager) Get(id string) (TaskDetail, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok {
		return TaskDetail{}, false
	}
	v := t.TaskView
	v.LogLineCount = len(t.logs)
	return TaskDetail{TaskView: v, Logs: append([]string(nil), t.logs...)}, true
}

func (m *TaskManager) Stop(id string) error {
	m.mu.Lock()
	t, ok := m.tasks[id]
	var cancel context.CancelFunc
	status := TaskStopped
	if ok {
		status = t.Status
		cancel = t.cancel
	}
	m.mu.Unlock()
	if !ok {
		return errors.New("找不到这个下载任务")
	}
	if status != TaskRunning || cancel == nil {
		return errors.New("这个任务已经结束")
	}
	cancel()
	return nil
}

func (m *TaskManager) ClearFinished() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := make([]string, 0, len(m.order))
	removed := 0
	for _, id := range m.order {
		if t := m.tasks[id]; t.Status == TaskRunning {
			kept = append(kept, id)
		} else {
			delete(m.tasks, id)
			removed++
		}
	}
	m.order = kept
	return removed
}

func (m *TaskManager) StopAll() {
	m.mu.Lock()
	cancels := make([]context.CancelFunc, 0)
	for _, t := range m.tasks {
		if t.Status == TaskRunning && t.cancel != nil {
			cancels = append(cancels, t.cancel)
		}
	}
	m.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (m *TaskManager) RunningCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, t := range m.tasks {
		if t.Status == TaskRunning {
			n++
		}
	}
	return n
}

// readLogLines turns byte output into readable log lines. It handles both \n
// and \r as line boundaries and discards ANSI cursor-control sequences, so a
// redirected progress bar cannot fill the log with escape codes.
func readLogLines(r io.Reader, emit func(string)) {
	br := bufio.NewReaderSize(r, 64*1024)
	var buf bytes.Buffer
	esc := byte(0)
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		line := strings.TrimRight(buf.String(), " \t\r")
		buf.Reset()
		if line != "" {
			emit(line)
		}
	}
	for {
		b, err := br.ReadByte()
		if err != nil {
			flush()
			return
		}
		if esc == 1 {
			if b == '[' {
				esc = 2
			} else {
				esc = 0
			}
			continue
		}
		if esc == 2 {
			// CSI sequences end in a byte from @ to ~.
			if b >= 0x40 && b <= 0x7e {
				esc = 0
			}
			continue
		}
		if b == 0x1b {
			esc = 1
			continue
		}
		if b == '\n' || b == '\r' {
			flush()
			continue
		}
		if b == '\b' || (b < 0x20 && b != '\t') || b == 0x7f {
			continue
		}
		if b == '\t' {
			b = ' '
		}
		buf.WriteByte(b)
		if buf.Len() >= 4096 {
			flush()
		}
	}
}
