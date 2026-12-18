package webui

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const progressEventPrefix = "BOOKGET_PROGRESS "

// TaskProgress is the small, log-free status shown on a task card.
// Percent is the overall completion of the whole book/set, while FilePercent
// describes the single PDF or image currently being written.
type TaskProgress struct {
	Stage       string `json:"stage"`
	Percent     int    `json:"percent"`
	Current     int    `json:"current,omitempty"`
	Total       int    `json:"total,omitempty"`
	Unit        string `json:"unit,omitempty"`
	FileName    string `json:"fileName,omitempty"`
	FilePercent int    `json:"filePercent,omitempty"`
	Detail      string `json:"detail"`
}

type downloadProgressEvent struct {
	Kind    string `json:"kind"`
	Done    uint64 `json:"done"`
	Total   uint64 `json:"total"`
	Percent int    `json:"percent"`
	File    string `json:"file"`
}

var (
	progressTitleLine  = regexp.MustCompile(`(?:^|\s)书名\s*[:：]\s*(.+?)\s*$`)
	progressVolumeLine = regexp.MustCompile(`(?:Get\s+)?(\d+)\s*/\s*(\d+)\s+volume\b`)
	progressPageLine   = regexp.MustCompile(`\bGet\s+(\d+)\s*/\s*(\d+)\b`)
)

func newTaskProgress() TaskProgress {
	return TaskProgress{Stage: "preparing", Detail: "正在连接馆藏，读取书目信息…"}
}

func clampPercent(value int) int {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func refreshProgressDetail(p *TaskProgress) {
	switch p.Stage {
	case "downloading":
		if p.Total > 0 && p.Current > 0 {
			unit := p.Unit
			if unit == "" {
				unit = "项"
			}
			detail := fmt.Sprintf("正在下载第 %d %s，共 %d %s", p.Current, unit, p.Total, unit)
			if p.FileName != "" {
				detail += fmt.Sprintf(" · 当前文件 %d%%", p.FilePercent)
			}
			p.Detail = detail
		} else if p.FileName != "" {
			p.Detail = fmt.Sprintf("正在下载 %s · 当前文件 %d%%", p.FileName, p.FilePercent)
		} else {
			p.Detail = "正在下载，等待第一个文件…"
		}
	case "preparing":
		p.Detail = "正在连接馆藏，读取书目信息…"
	}
}

// applyTaskProgressLine consumes a line of CLI output. It returns true when the
// line is a machine progress event and should not be retained as a log line.
func applyTaskProgressLine(t *task, line string) bool {
	p := &t.Progress
	if idx := strings.Index(line, progressEventPrefix); idx >= 0 {
		payload := strings.TrimSpace(line[idx+len(progressEventPrefix):])
		var event downloadProgressEvent
		if err := json.Unmarshal([]byte(payload), &event); err == nil && event.Total > 0 && event.Kind == "file" {
			p.Stage = "downloading"
			p.FileName = event.File
			if event.Percent < 0 {
				event.Percent = 0
			}
			if event.Percent == 0 && event.Done > 0 {
				event.Percent = int(event.Done * 100 / event.Total)
			}
			p.FilePercent = clampPercent(event.Percent)
			if p.Total > 0 && p.Current > 0 {
				completed := p.Current - 1
				if completed < 0 {
					completed = 0
				}
				overall := (float64(completed) + float64(p.FilePercent)/100) / float64(p.Total) * 100
				p.Percent = int(overall)
			} else {
				p.Percent = p.FilePercent
			}
			// The process may still be renaming/finishing the final file.
			if p.Percent >= 100 {
				p.Percent = 99
			}
			refreshProgressDetail(p)
		}
		return true
	}

	if match := progressTitleLine.FindStringSubmatch(line); match != nil {
		if title := strings.TrimSpace(match[1]); title != "" && strings.TrimSpace(t.Name) == "" {
			t.DisplayName = title
		}
		return false
	}

	if match := progressVolumeLine.FindStringSubmatch(line); match != nil {
		current, _ := strconv.Atoi(match[1])
		total, _ := strconv.Atoi(match[2])
		if total > 0 && current > 0 && current <= total {
			p.Stage = "downloading"
			p.Unit = "册"
			p.Current = current
			p.Total = total
			p.FileName = ""
			p.FilePercent = 0
			p.Percent = (current - 1) * 100 / total
			refreshProgressDetail(p)
		}
		return false
	}

	if match := progressPageLine.FindStringSubmatch(line); match != nil {
		current, _ := strconv.Atoi(match[1])
		total, _ := strconv.Atoi(match[2])
		if total > 0 && current > 0 && current <= total {
			p.Stage = "downloading"
			p.Unit = "页"
			p.Current = current
			p.Total = total
			p.FileName = ""
			p.FilePercent = 0
			p.Percent = (current - 1) * 100 / total
			refreshProgressDetail(p)
		}
		return false
	}
	return false
}

func finishTaskProgress(t *task, status TaskStatus) {
	p := &t.Progress
	switch status {
	case TaskCompleted:
		p.Stage = "completed"
		p.Percent = 100
		if p.FileName != "" {
			p.FilePercent = 100
		}
		switch p.Unit {
		case "册":
			p.Detail = fmt.Sprintf("已完成，共 %d 册已保存", p.Total)
		case "页":
			p.Detail = fmt.Sprintf("已完成，共 %d 页已保存", p.Total)
		default:
			p.Detail = "已完成，文件已保存到书库"
		}
	case TaskStopped:
		p.Stage = "stopped"
		p.Detail = fmt.Sprintf("已停止，当前完成 %d%%。重新提交同一地址会跳过已完成文件。", p.Percent)
	case TaskFailed:
		p.Stage = "failed"
		p.Detail = "下载没有完成。可以重新提交同一地址，已完成的文件会自动跳过。"
	default:
		p.Stage = string(status)
	}
}
