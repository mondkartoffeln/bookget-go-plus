# Bookget GO+ v0.1.7

修复 `digitale-sammlungen.de`（巴伐利亚州立图书馆）的 IIIF 书籍显示“已完成”但文件夹为空的问题。

## 原因

- 该书 `bsb10150970` 的 202 页下载默认走了“分块拼图”路径，但该馆的 `info.json` 不提供拼图配置，因此每一页都在拼图前失败。
- 旧版 IIIF 下载循环把逐页错误当成普通日志忽略，进程最终仍返回成功；界面因此显示“已完成，共 202 页已保存”，实际没有任何文件。

## 修复

- `digitale-sammlungen.de` 的 IIIF 图片改用清单中提供的原图地址直接下载；v3 使用 `full/max/0/default.jpg`，v2 使用清单的 `resource.@id`，不再尝试无拼图信息的 dezoomify。
- 每一页下载失败的 IIIF 任务会返回失败，不再打印 `Download complete`；单链接命令行模式以非零退出码结束，界面显示“失败”而不是“已完成”。
- 其他站点保持原有 IIIF 分块策略，`IIIF 原图` 模式的行为不变。

## 验证

- 对 `bsb10150970` 前 2 页实测：下载地址为 `.../full/max/0/default.jpg`，生成 `0001.jpg`（228,189 字节）和 `0002.jpg`（254,868 字节），没有 `info.json` 请求和 dezoomify 报错，退出码 0。
- 用返回 404 的本地 IIIF 清单验证：退出码为 1，界面不会再误报完成。

## 下载

- `BookgetGOPlus-Setup.exe`：推荐 Windows 一键安装包。
- `bookget-go-plus-windows-amd64-portable.zip`：Windows 便携版。
- `bookget-go-plus-linux-amd64-cli.tar.gz`：Ubuntu 命令行版。
- `SHA256SUMS.txt`：附件校验值。

程序未做商业代码签名；Windows 可能出现未知发布者提示，可点“更多信息 → 仍要运行”。
