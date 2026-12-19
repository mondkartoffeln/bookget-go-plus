# Bookget GO+ v0.1.9

同步 Python版+ v0.5.10 / v0.5.11 的书库优化：

## 文件直接打开

- “我的书库”里点击 PDF、图片等单个文件时，直接用系统默认应用打开；PDF 交给默认 PDF 阅读器，不再打开所在目录。
- 文件夹仍打开系统文件管理器，并恢复/置前对应的资源管理器窗口。
- Windows 使用 `ShellExecute(..., "open", ...)`；Linux/macOS 的 `xdg-open` 本来就直接传目标路径。
- API 错误文案改为“无效的文件或文件夹名”“这个文件或文件夹不存在，可能已被移动”。

## 书卡类型图标与整卡点击

- 文件夹卡片：文件夹图标。
- PDF 卡片：折角文档 + `PDF` 字样图标。
- jpg/jpeg/png/gif/tif/tiff/webp 卡片：图片图标。
- 其他文件：通用文件图标。
- 书卡左上角类型标签同步显示“文件夹 / PDF / 图片 / 文件”。
- 文件卡片和文件夹卡片一样整张可点击（封面、标题、元数据区、底部入口均可），并支持键盘 Enter / Space 及 `aria-label`。
- 文件底部入口文字由“在目录中显示”改为“用默认应用打开”。

## 验证

- `go test ./internal/webui ./cmd/... ./pkg/bookdir` 通过；Go 源码测试覆盖旧“仅文件夹整卡点击”行为已移除、文件/文件夹整卡点击、PDF/图片/通用文件图标路径，以及 Windows `openPath` 不再使用 `explorer /select` 而是 `ShellExecute` 默认打开。
- 说明：`go test ./...` 仍有 `pkg/hash` 的两条既有哈希输出版本相关失败（与本轮 webui 改动无关）；`go vet` 的既有 `unsafe.Pointer`/旧格式化告警也非本轮引入。
- 端口 47627 的已安装 Go+ 升级到 v0.1.9：`/api/health` 返回 `version 0.1.9`，安装的 UI/CLI 与 `dist/windows-amd64` 哈希一致；`app.js` 含类型图标与“用默认应用打开”，旧“在目录中显示”已消失。

## 下载

- `BookgetGOPlus-Setup.exe`
- `bookget-go-plus-windows-amd64-portable.zip`
- `bookget-go-plus-linux-amd64-cli.tar.gz`
- `SHA256SUMS.txt`
