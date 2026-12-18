[CmdletBinding()]
param(
    [switch]$Remove
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$installDir = Join-Path $env:LOCALAPPDATA 'Programs\BookgetGOPlus'
$desktop = [Environment]::GetFolderPath('Desktop')
$startPrograms = [Environment]::GetFolderPath('Programs')
$links = @(
    (Join-Path $desktop 'Bookget GO+.lnk'),
    (Join-Path $startPrograms 'Bookget GO+.lnk')
)

if ($Remove) {
    foreach ($link in $links) {
        if (Test-Path -LiteralPath $link) {
            Remove-Item -LiteralPath $link -Force
            Write-Host "已移除快捷方式: $link"
        }
    }
    if (Test-Path -LiteralPath $installDir) {
        Remove-Item -LiteralPath $installDir -Recurse -Force
        Write-Host "已移除本地程序副本: $installDir"
    }
    exit 0
}

$sourceDir = Join-Path $repo 'dist\windows-amd64'
$files = @('bookget-ui.exe', 'bookget.exe')
foreach ($name in $files) {
    if (-not (Test-Path -LiteralPath (Join-Path $sourceDir $name))) {
        throw "缺少成品文件: $sourceDir\$name"
    }
}
$iconSource = Join-Path $repo 'assets\bookget.ico'
if (-not (Test-Path -LiteralPath $iconSource)) {
    throw "缺少图标文件: $iconSource"
}

$running = Get-Process -Name 'bookget-ui' -ErrorAction SilentlyContinue | Where-Object {
    $_.Path -and ([IO.Path]::GetFullPath($_.Path) -ieq [IO.Path]::GetFullPath((Join-Path $installDir 'bookget-ui.exe')))
}
if ($running) {
    throw 'Bookget GO+ 界面正在运行。请先在界面“设置”里点“退出界面服务”，再重新运行安装脚本。'
}

New-Item -ItemType Directory -Force -Path $installDir | Out-Null
foreach ($name in $files) {
    Copy-Item -LiteralPath (Join-Path $sourceDir $name) -Destination (Join-Path $installDir $name) -Force
}
Copy-Item -LiteralPath $iconSource -Destination (Join-Path $installDir 'bookget.ico') -Force

$shell = New-Object -ComObject WScript.Shell
foreach ($link in $links) {
    $parent = Split-Path -Parent $link
    if (-not (Test-Path -LiteralPath $parent)) {
        New-Item -ItemType Directory -Force -Path $parent | Out-Null
    }
    $shortcut = $shell.CreateShortcut($link)
    $shortcut.TargetPath = Join-Path $installDir 'bookget-ui.exe'
    $shortcut.WorkingDirectory = $installDir
    $shortcut.IconLocation = (Join-Path $installDir 'bookget.ico') + ',0'
    $shortcut.Description = 'bookget GO+ 书库下载台'
    $shortcut.WindowStyle = 1
    $shortcut.Save()
}

Write-Host ''
Write-Host 'Bookget GO+ 已准备好。' -ForegroundColor Green
Write-Host '现在双击桌面上的「Bookget GO+」图标即可打开下载界面。'
Write-Host "程序副本: $installDir"
Write-Host '开始菜单里也会出现同名入口。'
