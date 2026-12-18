# Bookget GO+ v0.1.0

Windows 10/11 x64 的一键安装版，以及可选的便携版。

## 推荐下载

### `BookgetGOPlus-Setup.exe`

单文件安装程序，放到任意本地目录后双击：

- 弹窗询问是否安装；选择「是」还会在桌面创建图标，选「否」只安装不创建桌面图标，选「取消」退出。
- 安装到 `%LOCALAPPDATA%\Programs\BookgetGOPlus`，无需管理员权限。
- 始终创建开始菜单入口，安装完成后自动打开界面。
- 以后双击桌面的「Bookget GO+」图标即可打开。
- 这是 GUI 程序，没有命令行窗口；卸载只需退出界面服务后删除安装目录与快捷方式。

程序未做商业代码签名，Windows 可能提示“未知发布者”；可点“更多信息 → 仍要运行”。

### `bookget-go-plus-windows-amd64-portable.zip`

便携版：解压后双击 `bookget-ui.exe`。不安装、不询问桌面图标；`bookget.exe` 必须与它同目录。

## 本版内容

- Windows 下载界面：新下载、实时任务状态与日志、停止任务、书库浏览、下载目录设置、Windows 原生目录选择。
- 界面只监听本机回环地址，使用随机入口令牌与 HttpOnly、SameSite=Strict Cookie。
- 保留 Go+ 命令行增强：用户级持久目录、安全书本文件夹与映射、残缺文件不当作完成、原子落盘。
- 下载目录、每书一夹、安全命名和续传统一支持 Windows / Ubuntu；Ubuntu 使用命令行 `bookget-linux`。

## 校验

发布附件旁边另附 `SHA256SUMS.txt`。安装器和界面均从当前源码构建；安装程序内嵌的 `bookget.exe`、`bookget-ui.exe` 与便携包内文件一致。

## 已知边界

- 只构建了 Windows x64 图形界面；Linux 提供命令行程序。
- 安装器和 EXE 未签名，无法消除 SmartScreen 的未知发布者提示。
- 真实站点下载取决于来源站点可访问性及使用条款；e-rara 自动化仍受站点 robots/许可约束。
