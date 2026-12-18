# Bookget GO+ v0.1.5

精简新下载页，把首屏空间留给下载任务。

## 改了什么

- 去掉下载表单下方的模式说明：
  “自动识别会读取站点适配器；也可以直接给 IIIF 清单，让 bookget 从原图服务下载。”
- 去掉三条特性说明：“原图不重编码”“每本独立文件夹”“未写完不算完成”。
- 删除这些说明用不到的样式和脚本，并把下载任务区域上移，减少表单与任务列表之间的空白。
- 保留原有品牌、模式按钮（自动识别 / IIIF 原图）、书名框和开始下载按钮；进度条、百分比、中文任务状态与无日志界面均不变。

## 下载

- `BookgetGOPlus-Setup.exe`：推荐 Windows 一键安装包。
- `bookget-go-plus-windows-amd64-portable.zip`：Windows 便携版。
- `bookget-go-plus-linux-amd64-cli.tar.gz`：Ubuntu 命令行版。
- `SHA256SUMS.txt`：附件校验值。

程序未做商业代码签名；Windows 可能出现未知发布者提示，可点“更多信息 → 仍要运行”。
