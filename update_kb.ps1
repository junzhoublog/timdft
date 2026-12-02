# TIMDFT 知识库一键更新脚本
# 用途：语雀定时任务更新技能母本后，把六份 JSON 同步进 TIMDFT 并重编译。
# 用法：powershell -NoProfile -ExecutionPolicy Bypass -File update_kb.ps1
# 说明：
#   - 源：TeleAgent 技能 references/ 六份 JSON（母本）
#   - 动作：拷贝六份 JSON → backend/kb/ 与 skills/survey-delivery-fault-kb/references/
#     → 版本号第三位自增 → wails3 build → 产物校验 → git 提交（不推送）
#   - 幂等：母本无变化时跳过编译，退出码 0

$ErrorActionPreference = 'Stop'

# ---- 路径定位 ----
$root = $PSScriptRoot
$skillRef = 'C:\Users\zj\.config\TeleAgent\users\v1_public_1903020508072312836\skills\survey-delivery-fault-kb\references'
$kbDir = Join-Path $root 'backend\kb'
$skillDir = Join-Path $root 'skills\survey-delivery-fault-kb\references'

$files = @('kb_data.json','attachments_index.json','attachments_docs.json','images_index.json','image_desc.json','synonyms.json')

function Get-FileHash2([string]$p) {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try { ([BitConverter]::ToString($sha.ComputeHash([IO.File]::ReadAllBytes($p))) -replace '-','') } finally { $sha.Dispose() }
}

# ---- 变更检测（母本 vs backend/kb） ----
$changed = @()
foreach ($f in $files) {
    $src = Join-Path $skillRef $f
    $dst = Join-Path $kbDir $f
    if (-not (Test-Path $src)) { Write-Host "WARN 母本缺失: $f"; continue }
    if (-not (Test-Path $dst) -or (Get-FileHash2 $src) -ne (Get-FileHash2 $dst)) {
        $changed += $f
    }
}
if ($changed.Count -eq 0) {
    Write-Host 'NOCHANGE 知识库母本无变化，跳过编译'
    exit 0
}
Write-Host ("CHANGED: " + ($changed -join ', '))

# ---- 拷贝：backend/kb（编译基线）+ skills/.../references（.system 首启安装源） ----
foreach ($f in $changed) {
    Copy-Item (Join-Path $skillRef $f) (Join-Path $kbDir $f) -Force
    Copy-Item (Join-Path $skillRef $f) (Join-Path $skillDir $f) -Force
    Write-Host "synced: $f"
}

# ---- 版本号自增（build/config.yml 第三位 +1） ----
$cfg = Join-Path $root 'build\config.yml'
$lines = [IO.File]::ReadAllLines($cfg)
$bumped = $false
$newVer = ''
for ($i = 0; $i -lt $lines.Count; $i++) {
    if ($lines[$i] -match '^(\s*)version: "(\d+)\.(\d+)\.(\d+)"\s*$') {
        $indent = $Matches[1]
        $oldVer = "$($Matches[2]).$($Matches[3]).$($Matches[4])"
        $newVer = "$($Matches[2]).$($Matches[3]).$([int]$Matches[4] + 1)"
        $lines[$i] = "$($indent)version: `"$newVer`""
        $bumped = $true
        Write-Host "version: $oldVer -> $newVer"
        break
    }
}
if ($bumped) {
    [IO.File]::WriteAllLines($cfg, $lines)
} else {
    Write-Host 'WARN 未找到 version 字段，保持原版本号'
    $newVer = '1.0.0'
}

# ---- 清理 .system 旧安装（首启重装新版技能） ----
$sysDir = "$env:APPDATA\TIMDFT\skills\.system\survey-delivery-fault-kb"
if (Test-Path $sysDir) {
    # 删除磁盘层技能，让新 exe 首启以 embed 内的新版重装
    Remove-Item $sysDir -Recurse -Force
    Write-Host 'cleared .system/survey-delivery-fault-kb (will reinstall from new build)'
}
# 知识库磁盘层同样清空，让新 exe 重新 materialize 新基线
$kbDisk = "$env:APPDATA\TIMDFT\kb"
if (Test-Path $kbDisk) { Remove-Item $kbDisk -Recurse -Force; Write-Host 'cleared kb disk layer' }

# ---- 编译 ----
$toolsDir = Split-Path $root -Parent
$env:GOROOT = Join-Path $toolsDir 'tools\go'
$gitUsrBin = Join-Path $toolsDir 'tools\git\usr\bin'
$env:PATH = "$env:GOROOT\bin;$gitUsrBin;C:\Users\zj\go\bin;C:\Users\zj\.local\share\TeleAgent\runtimes\node;$env:PATH"
$env:GOPROXY = 'https://goproxy.cn,direct'
Push-Location $root
& 'C:\Users\zj\go\bin\wails3.exe' task common:update:build-assets *> $null
& 'C:\Users\zj\go\bin\wails3.exe' build VERSION=$newVer *> $null
if ($LASTEXITCODE -ne 0) { Write-Host "BUILD FAILED"; Pop-Location; exit 1 }
$exe = Join-Path $root 'bin\TIMDFT.exe'
$v = [System.Diagnostics.FileVersionInfo]::GetVersionInfo($exe)
Write-Host ("OK KB updated into TIMDFT.exe v" + $v.ProductVersion + " (" + [math]::Round((Get-Item $exe).Length/1MB,1) + "MB)")
Pop-Location
exit 0