# Bookget GO+ v0.1.10

修复：点击“退出界面服务”后，再点任务栏/桌面的 Bookget 图标，旧浏览器页仍显示“界面服务暂时停止了”，不能自动恢复。

## 原因

前端在用户主动退出后把 `app.shutdown` 设为 `true`，停止轮询并尝试 `window.close()`。如果旧标签页没有关闭，页面就永远不会再请求状态；再次点击图标虽然会启动新服务并打开 URL，但不一定能替换这个已经停止轮询的旧页。

## 修复

- 手动退出后不再停止轮询，也不再调用 `window.close()`；页面继续每 ~1.9 秒尝试 `/api/state`。
- 新的 `bookget-ui.exe` 启动服务后，旧页面下一次轮询成功就自动恢复为可用状态；版本、任务、书库等都会刷新。
- 重新连接后“退出界面服务”按钮恢复可点击。
- 离线提示改为“点击任务栏或桌面上的程序图标即可恢复；这个页面会自动重连”。
- 手动退出到恢复的过渡期用 `shutdownPending/shutdownObserved` 追踪，避免按钮在服务尚未真正退出时误启用。

## 验证

- 无头浏览器实测（安装版 v0.1.10）：设置“退出界面服务” → 离线横幅出现、退出按钮禁用 → 重新运行 `bookget-ui.exe` 启动服务 → 同一页面自动恢复（横幅隐藏、版本仍为 0.1.10、退出按钮恢复可点），无 JS 错误。
- `go test ./internal/webui ./cmd/... ./pkg/bookdir` 通过；已知 `pkg/hash` 的既有失败与本轮无关。
- Setup、portable ZIP、Linux CLI tar.gz 已重建并上传；本机安装版 `/api/health` 返回 version 0.1.10，UI/CLI 哈希与 dist 一致。

## 下载

- `BookgetGOPlus-Setup.exe`
- `bookget-go-plus-windows-amd64-portable.zip`
- `bookget-go-plus-linux-amd64-cli.tar.gz`
- `SHA256SUMS.txt`
