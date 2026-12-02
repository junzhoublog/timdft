# TIMDFT 知识库一键更新脚本（发布链全量版）
# 链路：技能母本变更检测 → 拷贝 → 版本自增 → wails3 build → UPX 压缩 → NSIS 安装包
#       → git 提交推送 → GitHub Release 发布（客户在应用内"检查更新"即可升级）
# 用法：powershell -NoProfile -ExecutionPolicy Bypass -File update_kb.ps1
# 说明：
#   - 源：TeleAgent 技能 references/ 六份 JSON（母本）
#   - 幂等：母本无变化时跳过一切，退出码 0
#   - 发布失败（网络等）不影响本地产物；下轮跑前可手动补发

$ErrorActionPreference = 'Stop'

# ---- 路径定位 ----
$root = $PSScriptRoot
$toolsDir = Split-Path $root -Parent
$skillRef = 'C:\Users\zj\.config\TeleAgent\users\v1_public_1903020508072312836\skills\survey-delivery-fault-kb\references'
$kbDir = Join-Path $root 'backend\kb'
$skillDir = Join-Path $root 'skills\survey-delivery-fault-kb\references'

$files = @('kb_data.json','attachments_index.json','attachments_docs.json','images_index.json','image_desc.json','synonyms.json')

function Get-FileHash2([string]$p) {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try { ([BitConverter]::ToString($sha.ComputeHash([IO.File]::ReadAllBytes($p))) -replace '-','') } finally { $sha.Dispose() }
}

# ---- 步骤 0：变更检测（母本 vs backend/kb） ----
$changed = @()
foreach ($f in $files) {
    $src = Join-Path $skillRef $f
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

# ---- 步骤 1：拷贝（编译基线 + .system 首启安装源） ----
foreach ($f in $changed) {
    Copy-Item (Join-Path $skillRef $f) (Join-Path $kbDir $f) -Force
    Copy-Item (Join-Path $skillRef $f) (Join-Path $skillDir $f) -Force
    Write-Host "synced: $f"
}

# ---- 步骤 2：版本号自增（第三位 +1） ----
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
if ($bumped) { [IO.File]::WriteAllLines($cfg, $lines) }
else { Write-Host 'WARN 未找到 version 字段'; exit 1 }

# ---- 步骤 3：清磁盘层（新 exe 首启重装新基线） ----
$sysDir = "$env:APPDATA\TIMDFT\skills\.system\survey-delivery-fault-kb"
if (Test-Path $sysDir) { Remove-Item $sysDir -Recurse -Force; Write-Host 'cleared .system skill' }
$kbDisk = "$env:APPDATA\TIMDFT\kb"
if (Test-Path $kbDisk) { Remove-Item $kbDisk -Recurse -Force; Write-Host 'cleared kb disk layer' }
# 关闭运行中的 TIMDFT（占用 bin\TIMDFT.exe 会挡住构建/UPX 覆盖）
$proc = Get-Process TIMDFT -ErrorAction SilentlyContinue
if ($proc) { Stop-Process -Id $proc.Id -Force; Start-Sleep -Seconds 3; Write-Host 'closed running TIMDFT' }

# ---- 步骤 4：编译 ----
# PS 5.1 在 $ErrorActionPreference='Stop' 下会把原生 exe 的 stderr 输出升级为
# 异常终止脚本（*> 重定向压不住）——原生工具一律走 cmd /c 包裹。
$env:GOROOT = Join-Path $toolsDir 'tools\go'
$gitUsrBin = Join-Path $toolsDir 'tools\git\usr\bin'
$nsis = 'C:\Program Files (x86)\NSIS'
$env:PATH = "$env:GOROOT\bin;$gitUsrBin;$nsis;C:\Users\zj\go\bin;C:\Users\zj\.local\share\TeleAgent\runtimes\node;$env:PATH"
$env:GOPROXY = 'https://goproxy.cn,direct'
Push-Location $root
try {
    # 原生工具统一走 Start-Process（带窗口抑制）：不受 PS 5.1 stderr 升级异常影响，
    # 也没有 cmd /c 的引号重解析问题。退出码与产物新鲜度双重校验。
    function Invoke-Native([string]$file, [string[]]$argList, [string]$wd, [int]$timeoutSec = 900) {
        $p = Start-Process -FilePath $file -ArgumentList $argList -WorkingDirectory $wd -WindowStyle Hidden -PassThru -Wait
        return $p.ExitCode
    }
    $wails = 'C:\Users\zj\go\bin\wails3.exe'
    $exe = Join-Path $root 'bin\TIMDFT.exe'
    $stampBefore = if (Test-Path $exe) { (Get-Item $exe).LastWriteTime } else { [datetime]::MinValue }

    [void](Invoke-Native $wails @('task', 'common:update:build-assets') $root)
    [void](Invoke-Native $wails @('build', "VERSION=$newVer") $root)
    if (-not (Test-Path $exe) -or (Get-Item $exe).LastWriteTime -le $stampBefore) {
        throw 'wails3 build FAILED（产物未更新）'
    }
    Write-Host ("builtin: v{0} ({1:N1}MB)" -f $newVer, ((Get-Item $exe).Length/1MB))

    # 步骤 5：UPX 压缩（上游 CI 同款；失败不中断）
    $upx = Join-Path $toolsDir 'tools\upx.exe'
    if (Test-Path $upx) {
        $rc = Invoke-Native $upx @('--best', '--lzma', $exe) $root
        if ($rc -eq 0) { Write-Host ("upx: {0:N1}MB" -f ((Get-Item $exe).Length/1MB)) }
        else { Write-Host 'WARN upx 失败，保持未压缩' }
    } else { Write-Host 'WARN upx 缺失，保持未压缩' }

    # 步骤 6：NSIS 安装包
    $inst = Join-Path $root 'bin\TIMDFT-amd64-installer.exe'
    $instBefore = if (Test-Path $inst) { (Get-Item $inst).LastWriteTime } else { [datetime]::MinValue }
    $rc = Invoke-Native 'C:\Program Files (x86)\NSIS\makensis.exe' @("-DARG_WAILS_AMD64_BINARY=$exe", 'project.nsi') (Join-Path $root 'build\windows\nsis')
    if (-not (Test-Path $inst) -or (Get-Item $inst).LastWriteTime -le $instBefore) {
        throw 'makensis FAILED（安装包未更新）'
    }
    Write-Host ("installer: {0:N1}MB" -f ((Get-Item $inst).Length/1MB))
} finally { Pop-Location }

# ---- 步骤 7：git 提交推送（Start-Process 隔离 stderr；失败不阻塞发布） ----
$gitExe = Join-Path $toolsDir 'tools\git\cmd\git.exe'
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

# ---- 步骤 8：GitHub Release 发布（客户应用内检查更新的数据源） ----
# gh 首选稳定位置（%LOCALAPPDATA%\Programs\gh，安全软件不删用户程序目录），回退 tools\gh.exe
$ghStable = Join-Path $env:LOCALAPPDATA 'Programs\gh\gh.exe'
$ghExe = if (Test-Path $ghStable) { $ghStable } else { Join-Path $toolsDir 'gh.exe' }
$releaseNotes = @"
## TIMDFT v$newVer

### 更新内容

- 装维知识库自动更新（主库/附件手册/图片语义）
- 内置技能同步更新

> 本版本由周一自动发布链生成。
"@
$notesPath = Join-Path $env:TEMP "timdft_release_notes.md"
[IO.File]::WriteAllText($notesPath, $releaseNotes, (New-Object System.Text.UTF8Encoding($false)))
$gitBin = Split-Path (Split-Path $gitExe -Parent) -Parent
$env:PATH = "$gitBin\cmd;$gitBin\bin;$toolsDir;$env:PATH"
$inst = Join-Path $root 'bin\TIMDFT-amd64-installer.exe'
# 生成 checksums.txt（应用内更新校验必需——上游 CI 也发布此文件）
# 注意：更新器 fetchChecksums 按资产名"精确等于 checksums.txt"匹配（checker.go），
# 资产名绝不能写成 "<安装包名>.checksums.txt"，否则更新器找不到校验文件会拒绝安装
$sha = Get-FileHash $inst -Algorithm SHA256
$checksumLine = "$($sha.Hash.ToLower())  TIMDFT-amd64-installer.exe"
$checksumsPath = Join-Path (Split-Path $inst -Parent) 'checksums.txt'
[IO.File]::WriteAllText($checksumsPath, "$checksumLine`n", (New-Object System.Text.UTF8Encoding($false)))
Write-Host ("checksums.txt: {0}  TIMDFT-amd64-installer.exe" -f $sha.Hash.ToLower())
# -R 指定仓库：gh 不在仓库目录里跑也不会找错 git 仓库
# 同时上传安装包 + checksums.txt（应用内更新校验必需）
$p = Start-Process -FilePath $ghExe -ArgumentList @('release', 'create', '-R', 'junzhoublog/timdft', "v$newVer", $inst, $checksumsPath, '--title', "TIMDFT v$newVer", '--notes-file', $notesPath, '--latest') -WindowStyle Hidden -PassThru -Wait
if ($p.ExitCode -eq 0) {
    Write-Host "PUBLISHED: https://github.com/junzhoublog/timdft/releases/tag/v$newVer"
} else {
    Write-Host 'WARN release create 失败——本地产物完好，可手动补发'
}
Remove-Item $notesPath -Force -ErrorAction SilentlyContinue
exit 0
