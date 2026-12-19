package app

import (
	"bookget/config"
	"bookget/pkg/bookdir"
	"bookget/pkg/downloader"
	"bookget/pkg/gohttp"
	"bookget/pkg/safefile"
	"bookget/pkg/terminal"
	"bookget/pkg/util"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ChinaNlc struct {
	dm     *downloader.DownloadManager
	ctx    context.Context
	cancel context.CancelFunc
	client *http.Client
	jar    *cookiejar.Jar

	rawUrl    string
	parsedUrl *url.URL
	savePath  string
	bookId    string
	bookTitle string

	body        []byte
	dataType    int //0=pdf,1=pic
	aid         string
	vectorBooks []string
}

func NewChinaNlc() *ChinaNlc {
	ctx, cancel := context.WithCancel(context.Background())
	dm := downloader.NewDownloadManager(ctx, cancel, config.Conf.MaxConcurrent)

	// 创建自定义 Transport 忽略 SSL 验证
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}
	jar, _ := cookiejar.New(nil)

	return &ChinaNlc{
		// 初始化字段
		dm:     dm,
		client: &http.Client{Timeout: config.Conf.Timeout * time.Second, Jar: jar, Transport: tr},
		ctx:    ctx,
		cancel: cancel,
		jar:    jar,
	}
}

func (r *ChinaNlc) GetRouterInit(sUrl string) (map[string]interface{}, error) {
	r.rawUrl = sUrl
	r.parsedUrl, _ = url.Parse(sUrl)
	msg, err := r.Run()
	return map[string]interface{}{
		"type": "dzicnlib",
		"url":  sUrl,
		"msg":  msg,
	}, err
}

func (r *ChinaNlc) Run() (msg string, err error) {
	if strings.Contains(r.rawUrl, "OutOpenBook/Open") {
		r.body, _ = r.getBody(r.rawUrl)
		r.bookId = r.getBookId(string(r.body))
		r.bookTitle = extractNlcTitle(r.body)
		if r.bookTitle != "" {
			log.Printf("书名：%s\n", r.bookTitle)
		}
	} else {
		r.bookId = r.getBookId(r.rawUrl)
	}
	if r.bookId == "" {
		return "requested URL was not found.", err
	}
	return r.download()
}

func (r *ChinaNlc) getBookId(sUrl string) (bookId string) {
	var (
		// 预编译正则表达式
		identifierRegex = regexp.MustCompile(`identifier\s*=\s*["']([^"']+)["']`)
		fidRegex        = regexp.MustCompile(`fid=([A-Za-z0-9]+)`)
	)

	// 尝试第一种匹配模式
	if matches := identifierRegex.FindStringSubmatch(sUrl); matches != nil {
		return matches[1]
	}

	// 尝试第二种匹配模式
	if matches := fidRegex.FindStringSubmatch(sUrl); matches != nil {
		return matches[1]
	}

	// 默认返回空字符串
	return ""
}

func (r *ChinaNlc) download() (msg string, err error) {
	//单册PDF
	if strings.Contains(r.rawUrl, "OutOpenBook/OpenObjectBook") {
		r.savePath = config.Conf.Directory
		v, _ := r.identifier(r.rawUrl)
		defaultName := v.Get("bid")

		customName := manualName(defaultName, "请输入新文件名（不含扩展名，直接回车使用默认 %s）: ")
		filename := bookdir.SafeName(customName, defaultName) + ".pdf"
		err = r.doPdfUrl(r.rawUrl, filename)
		return "", err
	}
	//单张图
	if strings.Contains(r.rawUrl, "OutOpenBook/OpenObjectPic") {
		r.savePath = config.Conf.Directory
		canvases, err := r.getCanvases()
		if err != nil || canvases == nil {
			return "", err
		}
		log.Printf("  %d pages \n", len(canvases))
		r.do(canvases)
		return "", err
	}
	//对照阅读单册
	if strings.Contains(r.rawUrl, "OpenTwoObjectBook") {
		r.savePath = config.Conf.Directory
		v, _ := r.identifier(r.rawUrl)

		name1 := v.Get("bid")
		name2 := v.Get("cid")
		if base := strings.TrimSpace(config.Conf.Name); base != "" {
			name1 = base + "_" + name1
			name2 = base + "_" + name2
		} else if config.InteractiveName() {
			name1 = readInteractiveName(fmt.Sprintf("请输入第一卷的新文件名（不含扩展名，直接回车使用默认 %s）: ", name1), name1)
			name2 = readInteractiveName(fmt.Sprintf("请输入第二卷的新文件名（不含扩展名，直接回车使用默认 %s）: ", name2), name2)
		}
		err = r.doPdfUrl(fmt.Sprintf("%s://%s/OutOpenBook/OpenObjectBook?aid=%s&bid=%s", r.parsedUrl.Scheme, r.parsedUrl.Host, v.Get("aid"), v.Get("bid")), bookdir.SafeName(name1, v.Get("bid"))+".pdf")
		if err != nil {
			return "", err
		}
		err = r.doPdfUrl(fmt.Sprintf("%s://%s/OutOpenBook/OpenObjectBook?aid=%s&bid=%s", r.parsedUrl.Scheme, r.parsedUrl.Host, v.Get("aid"), v.Get("cid")), bookdir.SafeName(name2, v.Get("cid"))+".pdf")
		return "", err
	}
	//多册/多图
	err = r.downloadForPDFs()
	if err != nil {
		fmt.Println(err)
		return "getVolumes", err
	}
	//矢量多册PDF
	if err = r.downloadForOCR(); err != nil {
		fmt.Println(err)
		return "getVolumes", err
	}
	return "", nil
}

func (r *ChinaNlc) do(imgUrls []string) (msg string, err error) {
	if imgUrls == nil {
		return
	}
	fmt.Println()
	referer := url.QueryEscape(r.rawUrl)
	size := len(imgUrls)
	var wg sync.WaitGroup
	q := QueueNew(int(config.Conf.Threads))
	for i, uri := range imgUrls {
		if uri == "" || !config.PageRange(i, size) {
			continue
		}
		sortId := fmt.Sprintf("%04d", i+1)
		filename := sortId + config.Conf.FileExt
		dest := filepath.Join(r.savePath, filename)
		if safefile.ValidateFile(dest) == nil {
			continue
		}

		imgUrl := uri
		log.Printf("Get %d/%d, URL: %s\n", i+1, size, imgUrl)
		wg.Add(1)
		q.Go(func() {
			defer wg.Done()
			opts := gohttp.Options{
				DestFile:    dest,
				Overwrite:   false,
				Concurrency: 1,
				CookieFile:  config.Conf.CookieFile,
				HeaderFile:  config.Conf.HeaderFile,
				CookieJar:   r.jar,
				Headers: map[string]interface{}{
					"User-Agent": config.Conf.UserAgent,
					"Referer":    referer,
				},
			}
			if _, err := gohttp.FastGet(r.ctx, imgUrl, opts); err != nil {
				log.Printf("下载失败: %s: %v", imgUrl, err)
			}
			util.PrintSleepTime(config.Conf.Sleep)
			fmt.Println()
		})
	}
	wg.Wait()
	fmt.Println()
	return "", err
}

func (r *ChinaNlc) downloadForPDFs() error {
	respVolume, err := r.getVolumes()
	if err != nil {
		return err
	}
	size := len(respVolume)
	if size == 0 {
		return errors.New("国图详情页没有解析到可下载的册链接；未报告下载完成")
	}

	defaultFolder := r.bookTitle
	if defaultFolder == "" {
		defaultFolder = r.bookId
	}
	if defaultFolder == "" {
		defaultFolder = "nlc_multivol_" + time.Now().Format("20060102_150405")
	}
	folderName, err := bookdir.ResolveFolder("nlc:multipdf:v2:"+r.bookId, strings.TrimSpace(config.Conf.Name),
		defaultFolder, "请输入保存该全套多册书籍的文件夹名", config.InteractiveName())
	if err != nil {
		return err
	}
	multiSavePath := filepath.Join(config.Conf.Directory, folderName)
	if r.bookTitle != "" {
		if err := migrateLegacyNlcFolder(config.Conf.Directory, r.bookId, folderName, size); err != nil {
			log.Printf("迁移旧国图文件名为书名失败: %v", err)
		}
	}

	var failures []error
	attempted := 0
	for i, vol := range respVolume {
		if !config.VolumeRange(i) {
			continue
		}
		attempted++
		volumeBase := nlcVolumeBase(folderName, i+1)
		//图片
		if strings.Contains(vol, "OpenObjectPic") {
			r.dataType = 1
			// 如果是多册里的图片，在专属文件夹下再建子目录
			r.savePath = filepath.Join(multiSavePath, volumeBase)
			if err := os.MkdirAll(r.savePath, 0755); err != nil {
				return err
			}
			canvases, err := r.getCanvases()
			if err != nil || canvases == nil {
				if err == nil {
					err = errors.New("页面没有返回图片列表")
				}
				failure := fmt.Errorf("第 %d/%d 册 %s 图片页读取失败: %w", i+1, size, volumeBase, err)
				log.Printf("下载失败: %v\n", failure)
				failures = append(failures, failure)
				continue
			}
			log.Printf(" %d/%d volume, %d pages \n", i+1, size, len(canvases))
			r.do(canvases)
		} else {
			//PDF
			r.savePath = multiSavePath // ⚡ 让每一册 PDF 都乖乖下到新建的专属文件夹中
			log.Printf("Get %d/%d volume, URL: %s\n", i+1, size, vol)
			filename := volumeBase + ".pdf"

			// 此时由于单册文件名在专属文件夹内，filename (0001.pdf) 不会和别本书冲突了！
			if err := r.downloadPdfVolume(vol, filename, volumeBase); err != nil {
				failure := fmt.Errorf("第 %d/%d 册 %s 下载失败: %w", i+1, size, volumeBase, err)
				log.Printf("下载失败: %v\n", failure)
				failures = append(failures, failure)
			}
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("%d/%d 册没有下载完成: %w", len(failures), attempted, errors.Join(failures...))
	}
	return nil
}

// downloadPdfVolume retries a failed volume with a fresh reader token.  A
// per-volume error must never be discarded: otherwise the process exits 0
// and the UI reports 100% even though a volume is missing.
func (r *ChinaNlc) downloadPdfVolume(sUrl, filename, volumeBase string) error {
	attempts := config.Conf.Retries
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		err := r.doPdfUrl(sUrl, filename)
		if err == nil {
			return nil
		}
		lastErr = err
		if r.ctx != nil && r.ctx.Err() != nil {
			return r.ctx.Err()
		}
		if attempt < attempts {
			log.Printf("%s 下载失败（第 %d/%d 次尝试），准备重试: %v\n", volumeBase, attempt, attempts, err)
			if config.Conf.Sleep > 0 {
				time.Sleep(time.Duration(config.Conf.Sleep) * time.Second)
			}
		}
	}
	return fmt.Errorf("尝试 %d 次后仍失败: %w", attempts, lastErr)
}

func (r *ChinaNlc) downloadForOCR() error {
	if r.vectorBooks == nil {
		return nil
	}
	size := len(r.vectorBooks)
	if size == 0 {
		return nil
	}

	defaultFolder := r.bookTitle
	if defaultFolder == "" {
		defaultFolder = r.bookId
	}
	if defaultFolder == "" {
		defaultFolder = "nlc_ocr_" + time.Now().Format("20060102_150405")
	}
	folderName, err := bookdir.ResolveFolder("nlc:ocr:v2:"+r.bookId, strings.TrimSpace(config.Conf.Name),
		defaultFolder, "请输入保存该全套 OCR 书籍的文件夹名", config.InteractiveName())
	if err != nil {
		log.Printf("确定 OCR 保存目录失败: %v", err)
		return fmt.Errorf("确定 OCR 保存目录失败: %w", err)
	}

	var failures []error
	attempted := 0
	for i, vol := range r.vectorBooks {
		if !config.VolumeRange(i) {
			continue
		}
		attempted++
		// ⚡ 改造：不再把所有书都塞进同一个 "ocr" 根目录，而是建立专属子文件夹，防止多本书冲突
		r.savePath = filepath.Join(CreateDirectory("ocr"), folderName)
		if err := os.MkdirAll(r.savePath, 0755); err != nil {
			failure := fmt.Errorf("第 %d/%d 册 %s 创建 OCR 目录失败: %w", i+1, size, folderName, err)
			log.Printf("下载失败: %v\n", failure)
			failures = append(failures, failure)
			continue
		}

		log.Printf("Get %d/%d volume, URL: %s\n", i+1, size, vol)

		// ⚡ 改造：文件名带上书名，整整齐齐
		filename := nlcVolumeBase(folderName, i+1) + ".pdf"

		if err := r.downloadPdfVolume(vol, filename, nlcVolumeBase(folderName, i+1)); err != nil {
			failure := fmt.Errorf("第 %d/%d 册 %s OCR 下载失败: %w", i+1, size, nlcVolumeBase(folderName, i+1), err)
			log.Printf("下载失败: %v\n", failure)
			failures = append(failures, failure)
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("%d/%d 册 OCR 没有下载完成: %w", len(failures), attempted, errors.Join(failures...))
	}
	return nil
}

func (r *ChinaNlc) getVolumes() (volumes []string, err error) {
	r.body, err = r.getBody(r.rawUrl)
	if err != nil {
		return nil, err
	}
	if title := extractNlcTitle(r.body); title != "" {
		r.bookTitle = title
		log.Printf("书名：%s\n", title)
	}
	text := util.SubText(string(r.body), "<div id=\"multiple\"", "id=\"catalogDiv\">")
	//取册数
	volumes = extractNlcOpenBookURLs(text, r.parsedUrl)
	//
	aid := ""
	if len(volumes) > 0 {
		match := regexp.MustCompile(`aid=([^&]+)`).FindStringSubmatch(volumes[0])
		if match != nil {
			aid = match[1]
		}
	}

	//对照阅读
	twoUrls := regexp.MustCompile(`openTwoBookNew\('([^"']+)','([^"']+)'`).FindAllStringSubmatch(text, -1)
	if twoUrls != nil && aid != "" {
		r.vectorBooks = make([]string, 0, len(twoUrls))
		for _, uri := range twoUrls {
			pageUrl := fmt.Sprintf("%s://%s/OutOpenBook/OpenObjectBook?aid=%s&bid=%s", r.parsedUrl.Scheme, r.parsedUrl.Host, aid, uri[2])
			r.vectorBooks = append(r.vectorBooks, pageUrl)
		}
	}
	return volumes, err
}

func (r *ChinaNlc) doPdfUrl(sUrl, filename string) error {
	dest := filepath.Join(r.savePath, filename)
	if safefile.ValidateFile(dest) == nil {
		log.Printf("⏭️ 文件已存在，自动跳过: %s\n", dest)
		return nil
	}

	v, err := r.identifier(sUrl)
	if err != nil {
		return err
	}
	tokenKey, timeKey, timeFlag := r.getToken(sUrl)

	//http://read.nlc.cn/menhu/OutOpenBook/getReaderNew
	//http://read.nlc.cn/menhu/OutOpenBook/getReaderRangeNew
	pdfUrl := fmt.Sprintf("%s://%s/menhu/OutOpenBook/getReaderNew?aid=%s&bid=%s&kime=%s&fime=%s",
		r.parsedUrl.Scheme, r.parsedUrl.Host, v.Get("aid"), v.Get("bid"), timeKey, timeFlag)

	opts := gohttp.Options{
		DestFile:    dest,
		Overwrite:   false,
		Concurrency: 1,
		CookieFile:  config.Conf.CookieFile,
		HeaderFile:  config.Conf.HeaderFile,
		CookieJar:   r.jar,
		Headers: map[string]interface{}{
			"User-Agent": config.Conf.UserAgent,
			"Referer":    "http://read.nlc.cn/static/webpdf/lib/WebPDFJRWorker.js",
			"Range":      "bytes=0-1",
			"myreader":   tokenKey,
		},
	}
	resp, err := gohttp.FastGet(r.ctx, pdfUrl, opts)
	if err != nil {
		if safefile.ValidateFile(dest) == nil {
			return nil
		}
		return err
	}
	if resp == nil {
		if safefile.ValidateFile(dest) == nil {
			return nil
		}
		return errors.New("PDF 下载未返回响应")
	}
	if resp.GetStatusCode() != 200 {
		return fmt.Errorf("PDF 下载返回状态码 %d", resp.GetStatusCode())
	}
	if err := safefile.ValidateFile(dest); err != nil {
		return fmt.Errorf("PDF 下载后校验失败: %w", err)
	}
	util.PrintSleepTime(config.Conf.Sleep)
	fmt.Println()
	return err
}

func (r *ChinaNlc) getCanvases() (canvases []string, err error) {
	v, err := r.identifier(r.rawUrl)
	if err != nil {
		return nil, err
	}
	bid, _ := strconv.ParseFloat(v.Get("bid"), 32)
	iBid := int(bid)
	//图片类型检测
	var pageUrl string
	aid := v.Get("aid")
	if aid == "495" || aid == "952" || aid == "467" || aid == "1080" {
		pageUrl = fmt.Sprintf("%s://%s/allSearch/openBookPic?id=%d&l_id=%s&indexName=data_%s",
			r.parsedUrl.Scheme, r.parsedUrl.Host, iBid, v.Get("lid"), aid)
	} else if aid == "022" {
		//中国记忆库图片 不用登录可以查看
		pageUrl = fmt.Sprintf("%s://%s/allSearch/openPic_noUser?id=%d&identifier=%s&indexName=data_%s",
			r.parsedUrl.Scheme, r.parsedUrl.Host, iBid, v.Get("did"), aid)
	} else {
		pageUrl = fmt.Sprintf("%s://%s/allSearch/openPic?id=%d&identifier=%s&indexName=data_%s",
			r.parsedUrl.Scheme, r.parsedUrl.Host, iBid, v.Get("did"), aid)
	}
	//
	bs, err := r.getBody(pageUrl)
	if err != nil {
		return
	}
	matches := regexp.MustCompile(`<img\s+src="(http|https)://(read|mylib).nlc.cn([^"]+)"`).FindAllSubmatch(bs, -1)
	for _, m := range matches {
		imgUrl := r.parsedUrl.Scheme + "://" + r.parsedUrl.Host + string(m[3])
		canvases = append(canvases, imgUrl)
	}
	return canvases, nil
}

func (r *ChinaNlc) identifier(sUrl string) (v url.Values, err error) {
	u, err := url.Parse(sUrl)
	if err != nil {
		return
	}
	m, _ := url.ParseQuery(u.RawQuery)
	if m["aid"] == nil || m["bid"] == nil {
		return nil, errors.New("error aid/bid")
	}
	return m, nil
}

func (r *ChinaNlc) getBody(apiUrl string) ([]byte, error) {
	referer := url.QueryEscape(apiUrl)
	cli := gohttp.NewClient(r.ctx, gohttp.Options{
		CookieFile: config.Conf.CookieFile,
		CookieJar:  r.jar,
		Headers: map[string]interface{}{
			"User-Agent": config.Conf.UserAgent,
			"Referer":    referer,
		},
	})
	resp, err := cli.Get(apiUrl)
	if err != nil {
		return nil, err
	}
	bs, _ := resp.GetBody()
	if resp.GetStatusCode() != 200 || bs == nil {
		return nil, errors.New(fmt.Sprintf("ErrCode:%d, %s", resp.GetStatusCode(), resp.GetReasonPhrase()))
	}
	return bs, nil
}

func (r *ChinaNlc) getToken(uri string) (tokenKey, timeKey, timeFlag string) {
	body, err := r.getBody(uri)
	if err != nil {
		log.Printf("Server unavailable: %s", err.Error())
		return
	}
	//<iframe id="myframe" name="myframe" src="" width="100%" height="100%" scrolling="no" frameborder="0" tokenKey="4ADAD4B379874C10864990817734A2BA" timeKey="1648363906519" timeFlag="1648363906519" sflag=""></iframe>
	params := regexp.MustCompile(`(tokenKey|timeKey|timeFlag)="([a-zA-Z0-9]+)"`).FindAllStringSubmatch(string(body), -1)
	//tokenKey := ""
	//timeKey := ""
	//timeFlag := ""
	for _, v := range params {
		if v[1] == "tokenKey" {
			tokenKey = v[2]
		} else if v[1] == "timeKey" {
			timeKey = v[2]
		} else if v[1] == "timeFlag" {
			timeFlag = v[2]
		}
	}
	return
}

func readInteractiveName(prompt, defaultName string) string {
	line, err := terminal.ReadLine(prompt)
	if err != nil && line == "" {
		return defaultName
	}
	if strings.TrimSpace(line) == "" {
		return defaultName
	}
	return strings.TrimSpace(line)
}

// manualName honours --name and --non-interactive. It never blocks a batch or
// scheduled run waiting for a person to type a name.
func manualName(defaultName, promptFormat string) string {
	if name := strings.TrimSpace(config.Conf.Name); name != "" {
		return name
	}
	if config.InteractiveName() {
		return readInteractiveName(fmt.Sprintf(promptFormat, defaultName), defaultName)
	}
	return defaultName
}
