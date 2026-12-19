# 簡介

bookget 数字古籍图书下载工具，已支持约 50+ 个数字图书馆。 

## 给其他人的 Windows 一键安装

不需要先装 Go、Python，也不需要打开终端：

1. 打开 [最新 Release](https://github.com/mondkartoffeln/bookget-go-plus/releases/latest)，下载 **`BookgetGOPlus-Setup.exe`**。放到任意有写入权限的本地目录，双击运行。
2. 弹出询问后选择：
   - **是**：安装到当前用户，并在桌面创建「Bookget GO+」图标；
   - **否**：安装，但不在桌面创建图标（开始菜单仍有入口）；
   - **取消**：不安装。
3. 安装位置是 `%LOCALAPPDATA%\Programs\BookgetGOPlus`，不需要管理员权限。安装完成后会自动打开一次浏览器界面。
4. 以后直接双击桌面的「Bookget GO+」图标，就会在浏览器中打开下载界面。

也可以下载 **`bookget-go-plus-windows-amd64-portable.zip`**：解压到任意目录，双击 `bookget-ui.exe` 直接运行，不安装、不改桌面。想删掉时：先在界面“设置”里退出服务，再删除 `%LOCALAPPDATA%\Programs\BookgetGOPlus` 以及桌面/开始菜单里的「Bookget GO+」快捷方式。

安装程序没有购买 Windows 代码签名证书。若 Windows 首次提示“未知发布者”或 SmartScreen 拦截，可点“更多信息 → 仍要运行”。这是未签名程序会遇到的常规提示，不代表程序来源已验证。

### 国图多册的文件夹和卷名

对于 `read.nlc.cn/allSearch/searchDetail?...` 这种整套书入口，国图适配器会从详情页读取根书名，不再用 FID 编号做文件夹名。例如《墨子》会保存为：

```text
墨子/
  墨子.卷001.pdf
  墨子.卷002.pdf
  墨子.卷003.pdf
  墨子.卷004.pdf
  墨子.卷005.pdf
  墨子.卷006.pdf
```

卷号按页面卷册顺序补足三位。用 `--name "自定义书名"` 时，文件夹和每册文件名都会使用这个书名。旧版生成的 `411999013732/411999013732_0001.pdf` 会在下载同一本书时原位迁移为上述名字，已存在的完整 PDF 会跳过，不重新下载。

## Windows / Ubuntu 跨平台增强

本分支保留了原版下载功能，并把下载目录、每书独立文件夹、手动命名和跳过已下载文件做成 Windows 与 Ubuntu 通用：

- **下载目录不再写死。** 优先级为 `--dir` > 环境变量 `BOOKGET_DIR` > 保存的个人设置 > 默认目录。`--dir` 只影响本次运行，不会改掉保存的设置。
- **个人设置不再放在程序旁边。** Windows 在 `%AppData%\bookget\config.json`，Ubuntu 在 `$XDG_CONFIG_HOME/bookget/config.json`（通常为 `~/.config/bookget/config.json`）；旧分叉的 `.bookget_pref.json` 会自动读取迁移。目录与书名的映射保存在同目录的 `folders.json`。
- **不再等键盘。** 交互终端第一次可以询问目录和书名；批量、计划任务或重定向输入时不会弹出问题。可用 `--name "书名"` 为本次运行指定名称，用 `--non-interactive` 明确禁止提问。
- **文件夹名同时满足两个平台规则。** 中文和空格可用；Windows 非法字符、保留设备名、结尾点和 `..` 会被避开；重名自动加 `-02`、`-03`，不会覆盖另一本书。
- **跳过的是“完整文件”。** 下载先写 `.part` 临时文件，JPEG/PNG/GIF 能完整解码（PDF 检查文件头与结尾）后才改成正式文件名。残缺文件不会冒充已完成，下次会补下。
- **多册失败不再误报完成。** 国图多册下载时某一册失败会按 `--retries` 重新获取 token 再试，仍失败则记录“第几册 + 文件名 + 原因”并继续保存其余册；最终进程返回失败，界面不会再显示 100% 已完成。空册列表也明确报错，不再静默成功。

示例（Windows PowerShell）：

```powershell
.\bookget.exe --dir "D:\我的 书库" --non-interactive --name "测试书" "https://example.org/book"
.\bookget.exe --dir "D:\我的 书库" --non-interactive --downloader_mode 2 --dzi=false "https://example.org/manifest.json"
```

Ubuntu 使用同一个命令形式，把程序名换成 `bookget-linux` 即可。只下载 IIIF 原图时建议加 `--dzi=false`，直接取 `full/full/0/default.jpg`，跳过逐块拼图。

## Windows 图形界面：`bookget-ui.exe`

**最省事的用法：双击桌面上的「Bookget GO+」图标。** 安装脚本会把程序和图标复制到 `%LOCALAPPDATA%\Programs\BookgetGOPlus`，并在桌面和开始菜单各放一个快捷方式。换电脑后，双击仓库里的 `install-windows-shortcut.cmd` 安装一次即可；以后更新成品前先退出界面服务，再双击该脚本。

`dist\windows-amd64\` 下的 `bookget-ui.exe` 是 Go+ 的新图形下载界面。把 `bookget.exe` 和 `bookget-ui.exe` 放在同一目录，**双击 `bookget-ui.exe`**：它会在固定的本机地址 `http://127.0.0.1:47627/` 启动服务并自动打开默认浏览器。再次双击只会复用已经运行的服务并打开页面，不会重复启动后台。界面没有控制台窗口，不需要安装 Node、Python 或额外浏览器扩展。

![书库下载台的下载进度界面](docs/bookget-ui-home.png)

![我的书库](docs/bookget-ui-library.png)

![设置页内的目录选择窗口](docs/bookget-ui-folder-picker.png)

- **新下载**：粘贴馆藏页或 IIIF 清单地址，选择“自动识别”或“IIIF 原图”，可填写本次书名。
- 下载表单去掉了模式说明和三条特性说明，减少首屏文字，把空间留给下载任务与进度。
- **下载任务**：实时显示书名、第几册（或第几页）、整套完成百分比和当前文件百分比。进度条与文字会随下载更新；运行中的任务可以停止。记录只清任务卡片，不删已下载文件。
- 界面说明文案保持中文，保留 bookget GO+ 品牌、IIIF 原图术语和 KB/MB 容量单位；不显示引擎日志，进度信息以进度条、百分比和简短中文状态呈现。
- **我的书库**：扫描当前下载目录，显示文件夹/文件、数量、大小和最近更新时间。书卡按类型显示大图标（文件夹用文件夹图标、PDF 用带“PDF”字样的折角文档图标、图片用图片图标、其他文件用通用文件图标）。文件夹和文件卡片都是整张卡片可点击（支持 Enter/Space）：点击文件夹任意位置打开文件管理器并恢复/置于前台，点击 PDF/图片等文件任意位置直接用系统默认应用打开（PDF 使用默认 PDF 阅读器），不再停在所在目录。
- **设置**：查看并保存默认下载目录；“浏览…”会在设置页上方打开同风格的目录选择窗口，支持快速位置、上一级、新建文件夹和“选择此文件夹”，不再弹出模糊的旧式系统对话框。保存位置与命令行相同（`%AppData%\bookget\config.json`），下次命令行下载也会使用。
- **仅本机**：界面只监听回环地址；API 校验回环 Host 与同源请求。地址固定，可以刷新或加入浏览器书签；界面服务短暂停止后，已打开的页面会自动重连，不需要重新找一次性链接。关闭标签页不会自动停止后台服务；不用时可在“设置”里点“退出界面服务”。

界面程序通过独立参数调用同目录的 `bookget.exe`，不会经过 shell；下载、命名、续传仍由 Go+ 命令行引擎完成。原仓库的 `bookget-gui` C++ 目录是上游旧界面源码，与这个新界面相互独立，用新界面不需要编译它。

从源码构建 Windows 命令行和图形界面：`make windows-amd64`。界面仅提供 Windows 成品；命令行仍支持 Ubuntu。

### 使用説明
1. 打开 [https://github.com/deweizhu/bookget/releases](https://github.com/deweizhu/bookget/releases/latest) 下载最新版。
1. [必读]使用手册wiki https://github.com/deweizhu/bookget/wiki 
1. 此项目代码仅供学习研究使用，欢迎有能力的朋友git clone 代码二次开发维护您自己的版本。

#### 源碼編譯
从源码构建，仅对计算机程序员参考。普通用户可直接跳过阅读。   
阅读 [golang 官方文档](https://golang.google.cn/doc/install) ，给您的电脑安装 golang 开发环境。
```shell
git clone https://github.com/deweizhu/bookget.git
cd bookget

# 本地开发时可直接运行
make linux-amd64    # 编译Linux版本
make windows-amd64  # 编译Windows版本
make release        # 编译所有平台
```

- For Win可用环境：windows 10 x64 / windows 11 （自2024/01/12日起，引入bookget-gui只适用于Win10/11 x64系统）。

# 新書推薦

本書即以清代避諱為例，試探如何運用融合數位與傳統的e考據之法，重新定義避諱學2.0該有的研究模式。這將是治清代的文史工作者案頭不可或缺的一本專著。[^1]
-  [清代避諱研究](https://gpi.culture.tw/books/1011300273)
- 作者: 黃一農 / 黄一农
- 出版社: 台灣清華大學出版社
- 副标题: e考據的學術實踐
- 出版年: 2024-4
- ISBN: 9786269724987
[^1]:[https://gpi.culture.tw/books/1011300273](https://gpi.culture.tw/books/1011300273)

### 第三方社區/網站
- 书格 https://www.shuge.org
### Arch Linux AUR 可选包
以下是热心网友维护的 Linux 软件仓库，便于 Arch Linux 用户安装使用。
-  https://aur.archlinux.org/packages/bookget
-  https://aur.archlinux.org/packages/bookget-bin
-  https://aur.archlinux.org/packages/bookget-git
-  [bookget -  Arch Linux 中文维基](https://wiki.archlinuxcn.org/wiki/Bookget)
