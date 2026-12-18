# Bookget GO+ v0.1.2

国图（`read.nlc.cn`）多册书籍的默认命名改为人类可读的书名和卷号。

## 改了什么

- 从国图详情页读取书名，文件夹不再默认使用 `fid` 编号。
  例：`411999013732/` 改为 `墨子/`。
- 多册 PDF 的文件名改为 `<书名>.卷<三位序号>.pdf`。
  例：`411999013732_0001.pdf` 改为 `墨子.卷001.pdf`。
- 多册图片按卷建立 `墨子.卷001` 等子文件夹；OCR/矢量多册的文件名同步采用相同规则。
- 已经用旧版下载过的同一本书，再次处理该详情页时会原位迁移旧文件夹和文件名；只做改名，不重新下载完整 PDF。若新名字目录中已有内容，不覆盖。
- `--name "自定义书名"` 仍然优先；文件夹和卷名都使用自定义书名。

## 验证

用公开的《墨子》条目
`http://read.nlc.cn/allSearch/searchDetail?searchType=all&showType=1&indexName=data_892&fid=411999013732`
实测：原有 6 册 PDF 改名为 `墨子.卷001.pdf` 至 `墨子.卷006.pdf`，改名前后逐文件 SHA-256 一致；再次运行全部识别为已存在并跳过。

## 下载

- `BookgetGOPlus-Setup.exe`：推荐 Windows 一键安装包。
- `bookget-go-plus-windows-amd64-portable.zip`：Windows 便携版。
- `bookget-go-plus-linux-amd64-cli.tar.gz`：Ubuntu 命令行版。
- `SHA256SUMS.txt`：附件校验值。

程序未做商业代码签名；Windows 可能出现未知发布者提示，可点“更多信息 → 仍要运行”。
