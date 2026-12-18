package gohttp

import (
	"bookget/pkg/safefile"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func (r *Request) FastGet(uri string, opts ...Options) (resp *Response, err error) {
	if len(opts) > 0 {
		r.opts = opts[0]
		if !opts[0].Overwrite {
			if opts[0].DestFile != "" && safefile.ValidateFile(opts[0].DestFile) == nil {
				return nil, nil
			}
		}
		if opts[0].Concurrency == 1 {
			return Get(r.ctx, uri, opts...)
		}
	}
	d := &Download{
		ctx:         r.ctx,
		URL:         uri,
		Dest:        r.opts.DestFile,
		opts:        r.opts,
		Concurrency: r.opts.Concurrency,
	}
	d.mutex = new(sync.RWMutex)
	//多线程下载
	if err = d.ChunkInit(); err != nil {
		return nil, err
	}
	err = d.ChunkStart()
	resp = &Response{
		resp: nil,
		req:  r.req,
		err:  err,
	}
	return resp, err
}

// Init set defaults and split file into chunks and gets Info,
// you should call Init before Start
func (d *Download) ChunkInit() (err error) {
	// Set start time.
	d.startedAt = time.Now()

	// Set default context.
	if d.ctx == nil {
		d.ctx = context.Background()
	}

	// Get URL info and partial content support state
	if d.info, err = d.GetInfoOrDownload(); err != nil {
		return err
	}

	// Partial content not supported, and the file downladed.
	if d.info.Rangeable == false {
		return nil
	}

	// Set concurrency default.
	if d.Concurrency == 0 {
		d.Concurrency = getDefaultConcurrency()
	}

	// Set default chunk size
	if d.ChunkSize == 0 {
		d.ChunkSize = getDefaultChunkSize(d.info.Size, d.MinChunkSize, d.MaxChunkSize, uint64(d.Concurrency))
	}

	chunksLen := d.info.Size / d.ChunkSize
	d.chunks = make([]*Chunk, 0, chunksLen)

	// Set chunk ranges.
	for i := uint64(0); i < chunksLen; i++ {

		chunk := new(Chunk)
		d.chunks = append(d.chunks, chunk)

		chunk.Start = (d.ChunkSize * i) + i
		chunk.End = chunk.Start + d.ChunkSize
		if chunk.End >= d.info.Size || i == chunksLen-1 {
			chunk.End = d.info.Size - 1
			// Break on last chunk if i < chunksLen
			break
		}
	}

	return nil
}

// Try downloading the first byte of the file using a range request.
// If the server supports range requests, then we'll extract the length info from content-range,
// Otherwise this just downloads the whole file in one go
func (d *Download) GetInfoOrDownload() (*Info, error) {
	if d.opts.Headers == nil {
		d.opts.Headers = make(map[string]interface{})
	}
	d.opts.Headers["Range"] = "bytes=0-0"
	r := NewClient(d.ctx)
	r.Request("GET", d.URL, d.opts)
	_resp, err := r.cli.Do(r.req)
	if err != nil {
		return nil, err
	}
	if _resp == nil || _resp.Body == nil {
		return nil, fmt.Errorf("下载未返回响应")
	}
	defer _resp.Body.Close()

	info := &Info{}
	if _resp.ContentLength > 0 {
		atomic.StoreUint64(&info.Size, uint64(_resp.ContentLength))
	}

	if _resp.StatusCode >= 300 {
		return info, fmt.Errorf("Response status code is not ok: %d", _resp.StatusCode)
	}

	// Set content disposition non trusted name
	d.unsafeName = _resp.Header.Get("content-disposition")
	destTemp := safefile.PartPath(d.Path())
	if err := os.MkdirAll(filepath.Dir(d.Path()), 0755); err != nil {
		return info, err
	}
	dest, err := os.Create(destTemp)
	if err != nil {
		return info, err
	}
	written, copyErr := io.Copy(dest, io.TeeReader(_resp.Body, d))
	closeErr := dest.Close()
	if copyErr != nil {
		_ = os.Remove(destTemp)
		return info, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destTemp)
		return info, closeErr
	}
	if _resp.ContentLength >= 0 && written != _resp.ContentLength {
		_ = os.Remove(destTemp)
		return info, fmt.Errorf("下载不完整: 收到 %d 字节，应为 %d 字节", written, _resp.ContentLength)
	}

	if cr := _resp.Header.Get("content-range"); cr != "" && _resp.ContentLength == 1 {
		_ = os.Remove(destTemp)
		l := strings.Split(cr, "/")
		if len(l) == 2 {
			if length, err := strconv.ParseUint(l[1], 10, 64); err == nil {
				return &Info{Size: length, Rangeable: true}, nil
			}
		}
		return info, fmt.Errorf("Response includes content-range header which is invalid: %s", cr)
	}
	if err := safefile.PromoteFile(destTemp, d.Path()); err != nil {
		_ = os.Remove(destTemp)
		return info, err
	}
	return info, nil
}

// Start downloads the file chunks, and merges them.
// Must be called only after init
func (d *Download) ChunkStart() (err error) {
	// If the file was already downloaded during GetInfoOrDownload, then there will be no chunks
	if d.info.Rangeable == false {
		select {
		case <-d.ctx.Done():
			return d.ctx.Err()
		default:
			return nil
		}
	}

	// Otherwise there are always at least 2 chunks
	destTemp := safefile.PartPath(d.Path())
	if err := os.MkdirAll(filepath.Dir(d.Path()), 0755); err != nil {
		return err
	}
	file, err := os.Create(destTemp)
	if err != nil {
		return err
	}
	size := d.TotalSize()
	// Allocate the file completely so that we can write concurrently
	if err := file.Truncate(int64(size)); err != nil {
		_ = file.Close()
		_ = os.Remove(destTemp)
		return err
	}

	// Download chunks.
	atomic.StoreUint64(&d.size, 0)
	errs := make(chan error, 1)
	go d.dl(file, errs)
	err = <-errs
	closeErr := file.Close()
	if err != nil {
		_ = os.Remove(destTemp)
		return err
	}
	if closeErr != nil {
		_ = os.Remove(destTemp)
		return closeErr
	}
	if err := safefile.PromoteFile(destTemp, d.Path()); err != nil {
		_ = os.Remove(destTemp)
		return err
	}
	return nil
}

// Download chunks
func (d *Download) dl(dest io.WriterAt, errC chan error) {

	var workerWG sync.WaitGroup
	var progressWG sync.WaitGroup
	var errOnce sync.Once
	var firstErr error
	max := make(chan struct{}, d.Concurrency)
	if d.opts.Headers == nil {
		d.opts.Headers = make(map[string]interface{})
	}

	progressWG.Add(1)
	go dlProgressBar(&progressWG, d)

	for i := 0; i < len(d.chunks); i++ {

		max <- struct{}{}
		workerWG.Add(1)

		go func(i int) {
			defer workerWG.Done()
			defer func() { <-max }()

			// Concurrently download and write chunk
			if err := d.DownloadChunk(d.chunks[i], &OffsetWriter{dest, int64(d.chunks[i].Start)}); err != nil {
				errOnce.Do(func() { firstErr = err })
				return
			}
		}(i)
	}

	workerWG.Wait()
	d.stopProgress.Store(true)
	progressWG.Wait()
	errC <- firstErr
}

// DownloadChunk downloads a file chunk.
func (d *Download) DownloadChunk(c *Chunk, dest io.Writer) error {
	contentRange := fmt.Sprintf("bytes=%d-%d", c.Start, c.End)
	d.mutex.Lock()
	d.opts.Headers["Range"] = contentRange
	r := NewClient(d.ctx)
	r.Request("GET", d.URL, d.opts)
	d.mutex.Unlock()
	resp, err := r.cli.Do(r.req)
	if err != nil {
		return err
	}
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("分段下载未返回响应")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("服务器未返回分段内容: %s", resp.Status)
	}
	// Verify the length
	if resp.ContentLength != int64(c.End-c.Start+1) {
		return fmt.Errorf(
			"Range request returned invalid Content-Length: %d however the range was: %s",
			resp.ContentLength, contentRange,
		)
	}
	_, err = io.CopyN(dest, io.TeeReader(resp.Body, d), resp.ContentLength)
	return err
}

// RunProgress runs ProgressFunc based on Interval and updates lastSize.
func (d *Download) RunProgress() {

	//// Set default interval.
	//if d.Interval == 0 {
	//	d.Interval = uint64(400 / runtime.NumCPU())
	//}
	//
	//sleepd := time.Duration(d.Interval) * time.Millisecond

	//for {
	//
	//	if d.StopProgress {
	//		break
	//	}
	//
	//	// Context check.
	//	select {
	//	case <-d.ctx.Done():
	//		return
	//	default:
	//	}
	//
	//	// Run progress func.
	//	dlProgressBar(&wg, d)
	//
	//	// Update last size
	//	atomic.StoreUint64(&d.lastSize, atomic.LoadUint64(&d.size))
	//
	//	// Interval.
	//	time.Sleep(sleepd)
	//}
}
