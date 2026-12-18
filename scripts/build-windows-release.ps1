param(
    [string]$Go = 'go'
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $repo 'dist'
$winDir = Join-Path $dist 'windows-amd64'
$payload = Join-Path $repo 'cmd\bookget-setup\payload'

$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'

Push-Location $repo
try {
    & $Go build -mod=readonly -buildvcs=false -trimpath -ldflags '-s -w' -o (Join-Path $winDir 'bookget.exe') ./cmd/
    if ($LASTEXITCODE -ne 0) { throw 'Windows CLI build failed' }

    & $Go build -mod=readonly -buildvcs=false -trimpath -ldflags '-s -w -H=windowsgui' -o (Join-Path $winDir 'bookget-ui.exe') ./cmd/bookget-ui
    if ($LASTEXITCODE -ne 0) { throw 'Windows UI build failed' }

    if (Test-Path -LiteralPath $payload) {
        Remove-Item -LiteralPath $payload -Recurse -Force
    }
    New-Item -ItemType Directory -Force -Path $payload | Out-Null
    Copy-Item -LiteralPath (Join-Path $winDir 'bookget-ui.exe') -Destination (Join-Path $payload 'bookget-ui.exe')
    Copy-Item -LiteralPath (Join-Path $winDir 'bookget.exe') -Destination (Join-Path $payload 'bookget.exe')
    Copy-Item -LiteralPath (Join-Path $repo 'assets\bookget.ico') -Destination (Join-Path $payload 'bookget.ico')
    try {
        & $Go build -mod=readonly -buildvcs=false -trimpath -tags release -ldflags '-s -w -H=windowsgui' -o (Join-Path $winDir 'BookgetGOPlus-Setup.exe') ./cmd/bookget-setup
        if ($LASTEXITCODE -ne 0) { throw 'Setup build failed' }
    } finally {
        if (Test-Path -LiteralPath $payload) {
            Remove-Item -LiteralPath $payload -Recurse -Force
        }
    }
} finally {
    Pop-Location
}

# Portable ZIP for people who prefer not to use an installer.
Add-Type -AssemblyName System.IO.Compression.FileSystem
$stage = Join-Path $dist 'bookget-go-plus-windows-amd64-portable'
if (Test-Path -LiteralPath $stage) {
    Remove-Item -LiteralPath $stage -Recurse -Force
}
New-Item -ItemType Directory -Force -Path $stage | Out-Null
foreach ($name in @('bookget-ui.exe', 'bookget.exe')) {
    Copy-Item -LiteralPath (Join-Path $winDir $name) -Destination (Join-Path $stage $name)
}
Copy-Item -LiteralPath (Join-Path $repo 'assets\bookget.ico') -Destination (Join-Path $stage 'bookget.ico')
@'
Bookget GO+ 便携版（Windows 10/11 x64）

双击 bookget-ui.exe 即可在浏览器打开下载界面。
它会在同目录寻找 bookget.exe；这两个文件请放在一起。

想把程序安装到当前用户并创建桌面图标，请下载 Release 里的
BookgetGOPlus-Setup.exe 并双击。安装程序会先询问你是否需要桌面图标。

下载目录和书名等项目设置保存在 %AppData%\bookget\config.json。
'@ | Set-Content -LiteralPath (Join-Path $stage '使用说明.txt') -Encoding UTF8
$zip = Join-Path $dist 'bookget-go-plus-windows-amd64-portable.zip'
if (Test-Path -LiteralPath $zip) {
    Remove-Item -LiteralPath $zip -Force
}
[System.IO.Compression.ZipFile]::CreateFromDirectory($stage, $zip, [System.IO.Compression.CompressionLevel]::Optimal, $false)
Remove-Item -LiteralPath $stage -Recurse -Force
Write-Host "Built Setup and portable ZIP in $dist"
