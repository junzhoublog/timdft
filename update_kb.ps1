# TIMDFT 知识库一键更新脚本（发布链全量版 · 路径参数化）
# 链路：技能母本变更检测 → 拷贝（分片自动合并）→ 版本自增 → wails3 build → UPX 压缩
#       → NSIS 安装包 → git 提交推送 → GitHub Release 发布
# 用法：powershell -NoProfile -ExecutionPolicy Bypass -File update_kb.ps1
#       [-SkillRef <母本references目录>] [-ToolsDir <工具链目录>] [-NoPush] [-NoRelease]
# 路径解析顺序：显式参数 > 环境变量 TIMDFT_SKILL_REF / TIMDFT_TOOLS_DIR > 自动探测 > PATH。
# 幂等：母本无变化时跳过一切，退出码 0。发布失败不影响本地产物，可手动补发。

param(
    [string]$SkillRef = $env:TIMDFT_SKILL_REF,
    [string]$ToolsDir = $env:TIMDFT_TOOLS_DIR,
    [string]$Wails3,
    [string]$NsisDir,
    [string]$GhExe,
    [switch]$NoPush,
    [switch]$NoRelease
)

$ErrorActionPreference = 'Stop'

# ---- 路径定位（不再硬编码任何用户目录） ----
$root = $PSScriptRoot
if (-not $ToolsDir) { $ToolsDir = Join-Path $root '.temp\build-tools' }
if (-not $SkillRef) {
    $cand = Get-ChildItem "$env:USERPROFILE\.config\TeleAgent\users\*\skills\survey-delivery-fault-kb\references" -Directory -ErrorAction SilentlyContinue |
        Sort-Object LastWriteTime -Descending | Select-Object -First 1
    if ($cand) { $SkillRef = $cand.FullName }
}
if (-not $SkillRef -or -not (Test-Path $SkillRef)) { throw "技能母本目录未找到：用 -SkillRef 或 TIMDFT_SKILL_REF 指定" }
$kbDir = Join-Path $root 'backend\kb'
$skillDir = Join-Path $root 'skills\survey-delivery-fault-kb\references'

if (-not $Wails3) {
    $w = Join-Path $ToolsDir 'bin\wails3.exe'
    $Wails3 = if (Test-Path $w) { $w } else { (Get-Command wails3 -ErrorAction SilentlyContinue).Source }
}
if (-not $Wails3) { throw 'wails3 未找到：用 -Wails3 指定或加入 PATH' }
if (-not $NsisDir) {
    $n = Join-Path $ToolsDir 'NSISPortable\App\NSIS'
    $NsisDir = if (Test-Path $n) { $n } else { 'C:\Program Files (x86)\NSIS' }
}
if (-not $GhExe) {
    $g1 = Join-Path $env:LOCALAPPDATA 'Programs\gh\gh.exe'
    $g2 = Join-Path $ToolsDir 'gh\bin\gh.exe'
    $GhExe = if (Test-Path $g1) { $g1 } elseif (Test-Path $g2) { $g2 } else { (Get-Command gh -ErrorAction SilentlyContinue).Source }
}
$goRoot = Get-ChildItem $ToolsDir -Directory -Filter 'go1.*' -ErrorAction SilentlyContinue |
    ForEach-Object { Join-Path $_.FullName 'go' } | Where-Object { Test-Path (Join-Path $_ 'bin\go.exe') } | Select-Object -First 1
if (-not $goRoot) { $goRoot = $env:GOROOT }
if (-not $goRoot) { throw 'Go 工具链未找到：ToolsDir 下需有 go1.*\go 或设置 GOROOT' }
$upx = @((Join-Path $ToolsDir 'upx\upx-5.3.1-win64\upx.exe'), (Join-Path $ToolsDir 'upx.exe')) | Where-Object { Test-Path $_ } | Select-Object -First 1
$gitExe = @((Join-Path $root '.tools\git\cmd\git.exe'), (Get-Command git -ErrorAction SilentlyContinue).Source) | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
$python = (Get-Command python -ErrorAction SilentlyContinue).Source

$files = @('kb_data.json', 'attachments_index.json', 'images_index.json', 'image_desc.json', 'synonyms.json')

function Get-FileHash2([string]$p) {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try { ([BitConverter]::ToString($sha.ComputeHash([IO.File]::ReadAllBytes($p))) -replace '-', '') } finally { $sha.Dispose() }
}

# ---- 步骤 0：附件全文形态归一（母本分片 → 单文件，兼容 backend/kb 六文件 embed） ----
$docsName = 'attachments_docs.json'
$masterDocs = Join-Path $SkillRef $docsName
$parts = Get-ChildItem $SkillRef -Filter 'attachments_docs_part*.json' -ErrorAction SilentlyContinue | Sort-Object Name
if ($parts) {
    if (-not $python) { throw '母本为分片形态但缺少 python，无法合并' }
    $masterDocs = Join-Path $env:TEMP 'timdft_attachments_docs_merged.json'
    & $python (Join-Path $root 'scripts\merge_kb_docs.py') $SkillRef $masterDocs
    if ($LASTEXITCODE -ne 0) { throw '附件分片合并失败' }
}

# ---- 步骤 0b：变更检测（母本 vs backend/kb） ----
$changed = @()
foreach ($f in ($files + @($docsName))) {
    $src = if ($f -eq $docsName) { $masterDocs } else { Join-Path $SkillRef $f }
    $dst = Join-Path $kbDir $f
    if (-not (Test-Path $src)) { Write-Host "WARN 母本缺失: $f"; continue }
    if (-not (Test-Path $dst)) { $changed += $f; continue }
    if ((Get-FileHash2 $src) -ne (Get-FileHash2 $dst)) { $changed += $f }
}
if ($changed.Count -eq 0) {
    Write-Host 'NOCHANGE 知识库母本无变化，跳过编译与发布'
    exit 0
}
Write-Host ("CHANGED: " + ($changed -join ', '))

# ---- 步骤 1：拷贝（编译基线 + 首启安装源） ----
foreach ($f in $changed) {
    $src = if ($f -eq $docsName) { $masterDocs } else { Join-Path $SkillRef $f }
    Copy-Item $src (Join-Path $kbDir $f) -Force
    Copy-Item $src (Join-Path $skillDir $f) -Force
    Write-Host "synced: $f"
}
# 检索 CLI 与说明同步（母本更新时一并进仓库技能）
foreach ($rel in @('scripts\kb.py', 'SKILL.md')) {
    $src = Join-Path (Split-Path $SkillRef -Parent) $rel
    $dst = Join-Path (Split-Path $skillDir -Parent) $rel
    if ((Test-Path $src) -and ((Get-FileHash2 $src) -ne (Get-FileHash2 $dst))) {
        Copy-Item $src $dst -Force; Write-Host "synced: $rel"
    }
}

# ---- 步骤 2：版本号自增（第三位 +1） ----
$cfg = Join-Path $root 'build\config.yml'
$lines = [IO.File]::ReadAllLines($cfg)
$bumped = $false; $newVer = ''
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
if ($bumped) { [IO.File]::WriteAllLines($cfg, $lines) } else { Write-Host 'WARN 未找到 version 字段'; exit 1 }

# ---- 步骤 3：清磁盘层（新 exe 首启重装新基线） ----
$sysDir = "$env:APPDATA\TIMDFT\skills\.system\survey-delivery-fault-kb"
if (Test-Path $sysDir) { Remove-Item $sysDir -Recurse -Force; Write-Host 'cleared .system skill' }
$kbDisk = "$env:APPDATA\TIMDFT\kb"
if (Test-Path $kbDisk) { Remove-Item $kbDisk -Recurse -Force; Write-Host 'cleared kb disk layer' }
$proc = Get-Process TIMDFT -ErrorAction SilentlyContinue
if ($proc) { Stop-Process -Id $proc.Id -Force; Start-Sleep -Seconds 3; Write-Host 'closed running TIMDFT' }

# ---- 步骤 4：编译 ----
$env:GOROOT = $goRoot
$env:GOPATH = Join-Path $ToolsDir 'gopath'
$env:GOCACHE = Join-Path $ToolsDir 'gocache'
$env:GOMODCACHE = Join-Path $ToolsDir 'gomodcache'
$env:GOTMPDIR = Join-Path $ToolsDir 'gotmp'
$env:GOPROXY = 'https://goproxy.cn,direct'
$env:PATH = "$goRoot\bin;$(Split-Path $Wails3 -Parent);$NsisDir;$env:PATH"
Push-Location $root
try {
    function Invoke-Native([string]$file, [string[]]$argList, [string]$wd, [int]$timeoutSec = 900) {
        $p = Start-Process -FilePath $file -ArgumentList $argList -WorkingDirectory $wd -WindowStyle Hidden -PassThru -Wait
        return $p.ExitCode
    }
    $exe = Join-Path $root 'bin\TIMDFT.exe'
    $stampBefore = if (Test-Path $exe) { (Get-Item $exe).LastWriteTime } else { [datetime]::MinValue }
    [void](Invoke-Native $Wails3 @('build', "VERSION=$newVer") $root)
    if (-not (Test-Path $exe) -or (Get-Item $exe).LastWriteTime -le $stampBefore) { throw 'wails3 build FAILED（产物未更新）' }
    Write-Host ("builtin: v{0} ({1:N1}MB)" -f $newVer, ((Get-Item $exe).Length / 1MB))

    # 步骤 5：UPX 压缩（失败不中断）
    if ($upx) {
        $rc = Invoke-Native $upx @('--best', '--lzma', $exe) $root
        if ($rc -eq 0) { Write-Host ("upx: {0:N1}MB" -f ((Get-Item $exe).Length / 1MB)) } else { Write-Host 'WARN upx 失败，保持未压缩' }
    } else { Write-Host 'WARN upx 缺失，保持未压缩' }

    # 步骤 6：NSIS 安装包
    $inst = Join-Path $root 'bin\TIMDFT-amd64-installer.exe'
    $instBefore = if (Test-Path $inst) { (Get-Item $inst).LastWriteTime } else { [datetime]::MinValue }
    $rc = Invoke-Native (Join-Path $NsisDir 'makensis.exe') @("-DVERSION=$newVer", "-DARG_WAILS_AMD64_BINARY=$exe", 'project.nsi') (Join-Path $root 'build\windows\nsis')
    if ($rc -ne 0 -or -not (Test-Path $inst) -or (Get-Item $inst).LastWriteTime -le $instBefore) { throw 'makensis FAILED（安装包未更新）' }
    Write-Host ("installer: {0:N1}MB" -f ((Get-Item $inst).Length / 1MB))
} finally { Pop-Location }

# ---- 步骤 7：git 提交推送 ----
if ($gitExe -and -not $NoPush) {
    function Invoke-Git([string[]]$argList) {
        $p = Start-Process -FilePath $gitExe -ArgumentList $argList -WorkingDirectory $root -WindowStyle Hidden -PassThru -Wait
        return $p.ExitCode
    }
    [void](Invoke-Git @('add', '-A'))
    [void](Invoke-Git @('commit', '-m', "chore(release): knowledge base update -> v$newVer (auto)"))
    $pushed = $false
    foreach ($i in 1..4) {
        if ((Invoke-Git @('push')) -eq 0) { $pushed = $true; break }
        Start-Sleep -Seconds 8
    }
    if ($pushed) { Write-Host 'git: pushed' } else { Write-Host 'WARN git push 失败（不影响发布，可手动补推）' }
} else { Write-Host 'git: skipped' }

# ---- 步骤 8：GitHub Release（客户应用内检查更新的数据源） ----
$sha = Get-FileHash (Join-Path $root 'bin\TIMDFT-amd64-installer.exe') -Algorithm SHA256
$checksumLine = "$($sha.Hash.ToLower())  TIMDFT-amd64-installer.exe"
$checksumsPath = Join-Path $root 'bin\checksums.txt'
[IO.File]::WriteAllText($checksumsPath, "$checksumLine`n", (New-Object System.Text.UTF8Encoding $false))
Write-Host ("checksums.txt: {0}" -f $sha.Hash.ToLower())
if ($NoRelease -or -not $GhExe) {
    Write-Host 'release: skipped（-NoRelease 或 gh 缺失；本地产物完好，可手动补发）'
    exit 0
}
$releaseNotes = @"
## TIMDFT v$newVer

### 更新内容

- 装维知识库自动更新（主库/附件手册/图片语义）
- 内置技能同步更新

> 本版本由自动发布链生成。
"@
$notesPath = Join-Path $env:TEMP 'timdft_release_notes.md'
[IO.File]::WriteAllText($notesPath, $releaseNotes, (New-Object System.Text.UTF8Encoding $false))
$inst = Join-Path $root 'bin\TIMDFT-amd64-installer.exe'
$p = Start-Process -FilePath $GhExe -ArgumentList @('release', 'create', '-R', 'junzhoublog/timdft', "v$newVer", $inst, $checksumsPath, '--title', "TIMDFT v$newVer", '--notes-file', $notesPath, '--latest') -WindowStyle Hidden -PassThru -Wait
if ($p.ExitCode -eq 0) {
    Write-Host "PUBLISHED: https://github.com/junzhoublog/timdft/releases/tag/v$newVer"
} else {
    Write-Host 'WARN release create 失败——本地产物完好，可手动补发'
}
Remove-Item $notesPath -Force -ErrorAction SilentlyContinue
exit 0
