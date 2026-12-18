package gohttp

import (
	"bookget/pkg/safefile"
	"context"
	"encoding/json"
	"fmt"
	"golang.org/x/term"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings" // <-- 确保这一行存在
	"sync"
	"sync/atomic"
	"time"
)

var byteUnits = []string{"B", "KB", "MB", "GB", "TB", "PB"}
var machineProgressMu sync.Mutex

func ByteUnitString(n int64) string {
	var unit string
	size := float64(n)
	for i := 1; i < len(byteUnits); i++ {
		if size < 1000 {
			unit = byteUnits[i-1]
			break
		}

		size = size / 1000
	}

	return fmt.Sprintf("%.3g %s", size, unit)
}

// Info holds downloadable file info.
type Info struct {
	Size      uint64
	Rangeable bool
}

// Download holds downloadable file config and infos.
type Download struct {
	ctx            context.Context
	chunks         []*Chunk
	info           *Info
	startedAt      time.Time
	size, lastSize uint64

	Cookie                                          []http.Cookie
	Concurrency                                     int
	stopProgress                                    atomic.Bool
	URL, Dir, Dest, path, unsafeName                string
	Interval, ChunkSize, MinChunkSize, MaxChunkSize uint64
	opts                                            Options
	mutex                                           *sync.RWMutex
}

// TotalSize returns file total size (0 if unknown).
func (d *Download) TotalSize() uint64 {
	return atomic.LoadUint64(&d.info.Size)
}

// Size returns downloaded size.
func (d *Download) Size() uint64 {
	return atomic.LoadUint64(&d.size)
}

// Sleep returns download Sleep.
func (d *Download) Sleep() uint64 {
	return (atomic.LoadUint64(&d.size) - atomic.LoadUint64(&d.lastSize)) / d.Interval * 1000
}

// AvgSleep returns average download Sleep.
func (d *Download) AvgSleep() uint64 {

	if totalMills := d.TotalCost().Milliseconds(); totalMills > 0 {
		return uint64(atomic.LoadUint64(&d.size) / uint64(totalMills) * 1000)
	}

	return 0
}

// TotalCost returns download duration.
func (d *Download) TotalCost() time.Duration {
	return time.Now().Sub(d.startedAt)
}

// Write updates progress size.
func (d *Download) Write(b []byte) (int, error) {
	n := len(b)
	atomic.AddUint64(&d.size, uint64(n))
	return n, nil
}

// IsRangeable returns file server partial content support state.
func (d *Download) IsRangeable() bool {
	return d.info.Rangeable
}

func (r *Response) dlFile(d *Download) (size int64, err error) {
	defer func(d *Download) {
		d.stopProgress.Store(true)
	}(d)
	if err := os.MkdirAll(filepath.Dir(d.Dest), 0755); err != nil {
		return 0, err
	}
	destTemp := safefile.PartPath(d.Dest)
	file, err := os.Create(destTemp)
	if err != nil {
		return 0, err
	}
	size, err = io.Copy(file, io.TeeReader(r.resp.Body, d))
	closeErr := file.Close()
	if err != nil {
		_ = os.Remove(destTemp)
		return size, err
	}
	if closeErr != nil {
		_ = os.Remove(destTemp)
		return size, closeErr
	}
	if r.resp.ContentLength > 0 && size != r.resp.ContentLength {
		_ = os.Remove(destTemp)
		return size, fmt.Errorf("下载不完整: 收到 %d 字节，应为 %d 字节", size, r.resp.ContentLength)
	}
	if err := safefile.PromoteFile(destTemp, d.Dest); err != nil {
		_ = os.Remove(destTemp)
		return size, err
	}
	return size, nil
}
func dlProgressBar(wg *sync.WaitGroup, d *Download) {
	defer wg.Done()
	machine := os.Getenv("BOOKGET_PROGRESS") == "1"
	// Redirected output and scheduled tasks get no cursor-control characters.
	if !machine && !term.IsTerminal(int(os.Stdout.Fd())) {
		return
	}
	if d.Interval == 0 {
		d.Interval = uint64(400 / runtime.NumCPU())
	}
	sleepd := time.Duration(d.Interval) * time.Millisecond
	if machine && sleepd < 350*time.Millisecond {
		sleepd = 350 * time.Millisecond
	}
	started := false

	for {
		total := d.TotalSize()
		if total <= 0 {
			return
		}
		size := d.Size()
		pd := size * 100 / total
		if pd > 100 {
			pd = 100
		}
		if machine {
			// The web UI sets BOOKGET_PROGRESS and reads these one-line JSON
			// events. Normal CLI output is left untouched for people and scripts.
			payload, err := json.Marshal(struct {
				Kind    string `json:"kind"`
				Done    uint64 `json:"done"`
				Total   uint64 `json:"total"`
				Percent int    `json:"percent"`
				File    string `json:"file"`
			}{"file", size, total, int(pd), filepath.Base(d.Dest)})
			if err == nil {
				machineProgressMu.Lock()
				fmt.Fprintf(os.Stderr, "\nBOOKGET_PROGRESS %s\n", payload)
				machineProgressMu.Unlock()
			}
			atomic.StoreUint64(&d.lastSize, atomic.LoadUint64(&d.size))
			if pd == 100 {
				d.stopProgress.Store(true)
				break
			}
			if d.stopProgress.Load() {
				break
			}
			select {
			case <-d.ctx.Done():
				return
			default:
			}
			time.Sleep(sleepd)
			continue
		}
		termWidth, _, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil || termWidth < 30 {
			termWidth = 80
		}
		barLen := termWidth - 48
		if barLen < 10 {
			barLen = 10
		}
		if barLen > 60 {
			barLen = 60
		}
		filled := int(pd * uint64(barLen) / 100)
		if filled > barLen {
			filled = barLen
		}
		bar := "[" + strings.Repeat("#", filled) + strings.Repeat(".", barLen-filled) + "]"
		if !started && pd > 0 {
			fmt.Println("\n开始下载文件...")
			started = true
		}
		if pd > 0 {
			fmt.Printf("\r%s %3d%% %s/%s", bar, pd,
				ByteUnitString(int64(d.Size())), ByteUnitString(int64(d.TotalSize())))
		} else {
			fmt.Print("\r准备下载...")
		}

		atomic.StoreUint64(&d.lastSize, atomic.LoadUint64(&d.size))
		if pd == 100 {
			d.stopProgress.Store(true)
			fmt.Printf("\n下载完成，耗时 %s\n", d.TotalCost().Round(time.Second))
			break
		}
		if d.stopProgress.Load() {
			fmt.Println()
			break
		}
		select {
		case <-d.ctx.Done():
			return
		default:
		}
		time.Sleep(sleepd)
	}
}
