package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bookget/pkg/bookdir"
	"bookget/pkg/safefile"
	"bookget/pkg/terminal"
	"bookget/pkg/userconfig"

	"github.com/spf13/pflag"
)

type Input struct {
	DownloaderMode int  //自动检测下载URL。可选值[0|1|2]，;0=默认;1=通用批量下载（类似IDM、迅雷）;2= IIIF manifest.json 自动检测下载图片
	UseDzi         bool //启用Dezoomify下载IIIF

	DUrl       string
	UrlsFile   string //已废弃
	CookieFile string //输入 chttp.txt
	HeaderFile string //输入 header.txt

	Seq      string //页面范围 4:434
	SeqStart int
	SeqEnd   int
	Volume   string //册范围 4:434
	VolStart int
	VolEnd   int

	Sleep     int    //限速
	Directory string //下载文件存放目录，默认为用户目录/Downloads/bookget
	Format    string //;全高清图下载时，指定宽度像素（16开纸185mm*260mm，像素2185*3071）
	UserAgent string //自定义UserAgent

	Threads       int
	MaxConcurrent int
	Timeout       time.Duration //超时秒数
	Retries       int           //重试次数

	FileExt string //指定下载的扩展名
	Quality int    //JPG品质

	NonInteractive bool   //禁用所有交互提问（适合计划任务和输入重定向）
	Name           string //只用于本次运行的手动书名/文件夹名
	NoUpdateCheck  bool   //由界面调用时跳过 GitHub 版本检查，避免污染任务日志

	Help    bool
	Version bool
}

// InitErr is non-nil when Init failed for a reason other than --help or
// --version. main uses it to return a non-zero exit status.
var InitErr error

func Init(ctx context.Context) bool {
	InitErr = nil
	dir, err := os.Getwd()
	if err != nil || dir == "" {
		dir = "."
	}

	pflag.StringVarP(&Conf.DUrl, "input", "i", "", "下载 URL")
	pflag.StringVarP(&Conf.UrlsFile, "input-file", "I", "", "下载 URLs")
	pflag.StringVarP(&Conf.Directory, "dir", "O", "", "保存文件到目录（优先于保存的设置，只影响本次）")

	pflag.StringVarP(&Conf.Seq, "sequence", "p", "", "页面范围，如4:434")
	pflag.StringVarP(&Conf.Volume, "volume", "v", "", "多册图书，如10:20册，只下载10至20册")

	pflag.StringVar(&Conf.Format, "format", "full/full/0/default.jpg", "IIIF 图像请求URI")
	pflag.StringVarP(&Conf.UserAgent, "user-agent", "U", defaultUserAgent, "http头信息 user-agent")
	pflag.BoolVarP(&Conf.UseDzi, "dzi", "d", true, "使用 IIIF/DeepZoom 拼图下载")

	pflag.StringVarP(&Conf.CookieFile, "cookies", "C", filepath.Join(dir, "cookie.txt"), "cookie 文件")
	pflag.StringVarP(&Conf.HeaderFile, "headers", "H", filepath.Join(dir, "header.txt"), "header 文件")

	pflag.IntVarP(&Conf.Threads, "threads", "n", 1, "每任务最大线程数")
	pflag.IntVarP(&Conf.MaxConcurrent, "concurrent", "c", 16, "最大并发任务数")
	pflag.IntVar(&Conf.Quality, "quality", 80, "JPG品质，默认80")
	pflag.StringVar(&Conf.FileExt, "ext", ".jpg", "指定文件扩展名[.jpg|.tif|.png]等")
	pflag.IntVar(&Conf.Retries, "retries", 3, "下载重试次数")
	pflag.DurationVarP(&Conf.Timeout, "timeout", "T", 300, "网络超时（秒)")
	pflag.IntVar(&Conf.Sleep, "sleep", 3, "间隔睡眠几秒，一般情况 3-20")
	pflag.IntVarP(&Conf.DownloaderMode, "downloader_mode", "m", 0, "下载模式。可选值[0|1|2]，;0=默认;\n1=通用批量下载（类似IDM、迅雷）;\n2= IIIF manifest.json 自动检测下载图片")
	pflag.BoolVar(&Conf.NonInteractive, "non-interactive", false, "不询问目录或书名；适合计划任务和脚本")
	pflag.StringVar(&Conf.Name, "name", "", "本次运行使用的书名或文件夹名（只作用于本次）")
	pflag.BoolVar(&Conf.NoUpdateCheck, "no-update-check", false, "不检查 GitHub 上的上游新版本（界面调用时使用）")
	pflag.BoolVarP(&Conf.Help, "help", "h", false, "显示帮助")
	pflag.BoolVarP(&Conf.Version, "version", "V", false, "显示版本 -v")
	pflag.Parse()

	if Conf.Help {
		printHelp()
		return false
	}
	if Conf.Version {
		printVersion()
		return false
	}
	v := pflag.Arg(0)
	if strings.HasPrefix(v, "http") {
		Conf.DUrl = v
	}
	if Conf.UrlsFile != "" && !strings.Contains(Conf.UrlsFile, string(os.PathSeparator)) {
		Conf.UrlsFile = filepath.Join(dir, Conf.UrlsFile)
	}
	initSeqRange()
	initVolumeRange()

	downloadDir, statePath, err := resolveDownloadDir()
	if err != nil {
		InitErr = err
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		return false
	}
	if err := safefile.EnsureWritableDir(downloadDir); err != nil {
		InitErr = err
		fmt.Fprintf(os.Stderr, "错误: 下载目录不可用: %v\n", err)
		return false
	}
	Conf.Directory = downloadDir
	if err := bookdir.Init(downloadDir, statePath); err != nil {
		InitErr = err
		fmt.Fprintf(os.Stderr, "错误: 目录映射不可用: %v\n", err)
		return false
	}
	return true
}

// InteractiveInput reports whether a prompt is allowed for this run. A batch
// file or --non-interactive is enough to suppress every prompt, even when the
// command happens to inherit a TTY.
func InteractiveInput() bool {
	return !Conf.NonInteractive && Conf.UrlsFile == "" && terminal.IsInteractive()
}

// InteractiveName reports whether an interactive book-name prompt is allowed.
// Explicit --name always wins; --non-interactive and batch runs never wait.
func InteractiveName() bool {
	return InteractiveInput()
}

func printHelp() {
	printVersion()
	fmt.Println(`Usage: bookget [OPTION]... [URL]...`)
	pflag.PrintDefaults()
	fmt.Println()
	fmt.Println("Command-line --dir > BOOKGET_DIR > saved user setting > default.")
	fmt.Println("Saved settings live in the current user's config directory, not beside the exe.")
	fmt.Println("Original: https://github.com/deweizhu/bookget/")
}

func printVersion() {
	fmt.Printf("bookget v%s\n", Version)
}

func validateSavedDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("保存的下载目录为空")
	}
	return safefile.EnsureWritableDir(dir)
}

func promptDownloadDir(reason error) (string, error) {
	if reason != nil {
		fmt.Fprintf(os.Stderr, "原下载目录不可用（%v）。\n", reason)
	}
	defaultDir := userconfig.DefaultDownloadDir()
	fmt.Printf("\n请输入每次使用的默认下载目录。直接回车使用: %s\n", defaultDir)
	line, err := terminal.ReadLine("请输入默认下载目录: ")
	if err != nil && line == "" {
		return "", fmt.Errorf("未读到下载目录: %w", err)
	}
	input := strings.TrimSpace(line)
	if input == "" {
		return defaultDir, nil
	}
	if strings.HasPrefix(input, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			input = filepath.Join(home, strings.TrimLeft(input, "~\\/"))
		}
	}
	if abs, err := filepath.Abs(input); err == nil {
		input = abs
	}
	return input, nil
}

// resolveDownloadDir applies the documented precedence:
// --dir > BOOKGET_DIR > user config (or migrated legacy setting) > default.
// A command-line override never rewrites the user's saved default.
func resolveDownloadDir() (string, string, error) {
	configDir, err := userconfig.Dir()
	if err != nil {
		return "", "", fmt.Errorf("无法取得用户配置目录: %w", err)
	}
	statePath := filepath.Join(configDir, "folders.json")

	if dirSet := pflag.CommandLine.Changed("dir"); dirSet && strings.TrimSpace(Conf.Directory) != "" {
		dir, err := filepath.Abs(strings.TrimSpace(Conf.Directory))
		if err != nil {
			return "", "", err
		}
		return dir, statePath, safefile.EnsureWritableDir(dir)
	}
	if envDir := strings.TrimSpace(os.Getenv("BOOKGET_DIR")); envDir != "" {
		dir, err := filepath.Abs(envDir)
		if err != nil {
			return "", "", err
		}
		if err := safefile.EnsureWritableDir(dir); err != nil {
			return "", "", fmt.Errorf("BOOKGET_DIR 不可用: %w", err)
		}
		return dir, statePath, nil
	}

	interactive := InteractiveInput()
	cfg, found, loadErr := userconfig.Load()
	configPath, _ := userconfig.Path()
	fromLegacy := false
	var savedDir string
	if loadErr != nil {
		if !interactive {
			return "", "", fmt.Errorf("配置文件 %s 无法读取: %w", configPath, loadErr)
		}
		fmt.Fprintf(os.Stderr, "配置文件无法读取（%v）。\n", loadErr)
	} else if found {
		savedDir = strings.TrimSpace(cfg.DownloadDir)
	}

	if savedDir == "" && loadErr == nil {
		if exe, exeErr := os.Executable(); exeErr == nil {
			legacyPath := filepath.Join(filepath.Dir(exe), ".bookget_pref.json")
			if legacy, ok, legacyErr := userconfig.LoadLegacy(legacyPath); legacyErr == nil && ok {
				savedDir = strings.TrimSpace(legacy.DownloadDir)
				fromLegacy = savedDir != ""
			}
		}
	}

	if savedDir != "" {
		if abs, err := filepath.Abs(savedDir); err == nil {
			savedDir = abs
		}
		if err := validateSavedDir(savedDir); err == nil {
			if fromLegacy && loadErr == nil {
				_ = userconfig.Save(userconfig.Config{DownloadDir: savedDir})
			}
			return savedDir, statePath, nil
		} else if !interactive {
			return "", "", fmt.Errorf("保存的下载目录 %s 不可用: %w（请用 --dir 或修改 %s）", savedDir, err, configPath)
		} else {
			fmt.Fprintf(os.Stderr, "保存的下载目录不可用: %v\n", err)
		}
	}

	if interactive {
		chosen, err := promptDownloadDir(nil)
		if err != nil {
			return "", "", err
		}
		if err := safefile.EnsureWritableDir(chosen); err != nil {
			return "", "", err
		}
		if saveErr := userconfig.Save(userconfig.Config{DownloadDir: chosen}); saveErr != nil {
			return "", "", fmt.Errorf("无法保存配置到 %s: %w", configPath, saveErr)
		}
		return chosen, statePath, nil
	}

	// Non-interactive first run: use a sane default without writing a config
	// file. A later interactive run may still ask and remember a choice.
	return userconfig.DefaultDownloadDir(), statePath, nil
}
