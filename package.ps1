# TIMDFT 一键打包脚本：构建 → UPX 压缩 → NSIS 安装包
# 用法：powershell -NoProfile -ExecutionPolicy Bypass -File package.ps1 [版本号]
param([string]$Version = "1.0.0")
$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
$toolsDir = Split-Path $root -Parent
$env:GOROOT = Join-Path $toolsDir 'tools\go'
$gitUsrBin = Join-Path $toolsDir 'tools\git\usr\bin'
$nsis = 'C:\Program Files (x86)\NSIS'
$env:PATH = "$env:GOROOT\bin;$gitUsrBin;$nsis;C:\Users\zj\go\bin;C:\Users\zj\.local\share\TeleAgent\runtimes\node;$env:PATH"
$env:GOPROXY = 'https://goproxy.cn,direct'

Push-Location $root
try {
  # Native exes (wails3/upx/makensis) write progress to stderr. Under PS 5.1
  # Stop mode that becomes a terminating NativeCommandError even with *> $null.
  # Use Continue + explicit $LASTEXITCODE checks for every native call.
  $ErrorActionPreference = 'Continue'
  $buildStart = Get-Date

  # 0. Assemble the embedded offline runtime: node.exe + @playwright/mcp
  #    (with playwright/playwright-core deps) into runtime/, which
  #    runtime_bundle.go embeds into the exe and extracts on first run.
  $runtime = Join-Path $root 'runtime'
  Remove-Item -Recurse -Force (Join-Path $runtime 'node'),(Join-Path $runtime 'playwright-mcp') -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force -Path (Join-Path $runtime 'node') | Out-Null
  Copy-Item 'C:\Users\zj\.local\share\TeleAgent\runtimes\node\node.exe' (Join-Path $runtime 'node\node.exe')
  Copy-Item 'C:\Users\zj\.local\share\TeleAgent\runtimes\node\LICENSE' (Join-Path $runtime 'node\LICENSE') -ErrorAction SilentlyContinue
  $npxCache = Join-Path $env:LOCALAPPDATA 'npm-cache\_npx'
  $cache = Get-ChildItem $npxCache -Directory | Where-Object { Test-Path (Join-Path $_.FullName 'node_modules\@playwright\mcp\package.json') } | Sort-Object LastWriteTime -Descending | Select-Object -First 1
  if (-not $cache) { throw '@playwright/mcp not found in npx cache; run npx -y @playwright/mcp@latest once to populate it' }
  $dest = Join-Path $runtime 'playwright-mcp\node_modules'
  New-Item -ItemType Directory -Force -Path $dest | Out-Null
  robocopy (Join-Path $cache.FullName 'node_modules') $dest /E /NFL /NDL /NJH /NJS | Out-Null
  if ($LASTEXITCODE -gt 7) { throw "robocopy runtime failed ($LASTEXITCODE)" }
  # Stability-first: pin playwright/playwright-core to stable 1.66.1 by
  # REPLACING just those two package dirs (npm pack + extract), keeping
  # @playwright/mcp intact — `npm install` would prune it as "extraneous".
  $pwNm = Join-Path $runtime 'playwright-mcp\node_modules'
  $packDir = Join-Path $root '.temp\pw-stable'
  Remove-Item -Recurse -Force $packDir -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force -Path $packDir | Out-Null
  foreach ($spec in @('playwright@1.66.1','playwright-core@1.66.1')) {
    & npm.cmd pack $spec --pack-destination $packDir *> $null
    if ($LASTEXITCODE -ne 0) { throw "npm pack $spec failed" }
  }
  foreach ($p in @('playwright','playwright-core')) {
    Remove-Item -Recurse -Force (Join-Path $pwNm $p) -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force -Path (Join-Path $pwNm $p) | Out-Null
    $tgz = Get-ChildItem $packDir -Filter "$p-1.66.1.tgz" | Select-Object -First 1
    if (-not $tgz) { throw "missing $p-1.66.1.tgz" }
    # Git/MSYS tar treats "C:\..." as host:path; use /c/... form for -f.
    $tp = ($tgz.FullName -replace '\\','/') -replace '^([A-Za-z]):','/$1'
    Push-Location (Join-Path $pwNm $p)
    tar.exe -xzf $tp --strip-components=1
    $tarCode = $LASTEXITCODE
    Pop-Location
    if ($tarCode -ne 0) { throw "extract $p failed" }
  }
  Write-Host 'runtime: node.exe + @playwright/mcp staged'

  # 1. 构建前端 + Go
  & 'C:\Users\zj\go\bin\wails3.exe' task common:update:build-assets *> $null
  if ($LASTEXITCODE -ne 0) { throw "wails3 build-assets failed" }
  & 'C:\Users\zj\go\bin\wails3.exe' build VERSION=$Version *> $null
  if ($LASTEXITCODE -ne 0) { throw "wails3 build failed" }
  $exe = Join-Path $root 'bin\TIMDFT.exe'
  # 产物新鲜度守卫：wails3 失败但 $LASTEXITCODE 被吞掉时，旧 exe 仍会在这里通过
  # Test-Path，随后被 UPX/NSIS 原样打进安装包 —— 发出去的版本号对着旧代码。
  # 构建必须真的刷新过这个文件，否则宁可中断也不打包陈旧产物。
  if (-not (Test-Path $exe)) { throw "build produced no TIMDFT.exe" }
  if ((Get-Item $exe).LastWriteTime -lt $buildStart) {
    $stale = (Get-Item $exe).LastWriteTime.ToString('s')
    throw "TIMDFT.exe is stale (mtime $stale predates build start $($buildStart.ToString('s'))); refusing to package an old binary under version $Version"
  }
  Write-Host ("built: {0:N1}MB" -f ((Get-Item $exe).Length/1MB))

  # 2. UPX 压缩（上游 CI 同款：--best --lzma；失败则保留原 exe 继续）
  $upx = Join-Path $toolsDir 'tools\upx.exe'
  if (Test-Path $upx) {
    & $upx --best --lzma $exe *> $null
    if ($LASTEXITCODE -eq 0) {
      Write-Host ("upx: {0:N1}MB" -f ((Get-Item $exe).Length/1MB))
    } else { Write-Host 'WARN upx failed, shipping uncompressed' }
  } else { Write-Host 'WARN tools\upx.exe missing, shipping uncompressed' }

  # 3. NSIS 安装包
  Push-Location (Join-Path $root 'build\windows\nsis')
  & 'C:\Program Files (x86)\NSIS\makensis.exe' "-DARG_WAILS_AMD64_BINARY=$exe" project.nsi *> $null
  if ($LASTEXITCODE -ne 0) { Pop-Location; throw "makensis failed" }
  Pop-Location
  $inst = Join-Path $root 'bin\TIMDFT-amd64-installer.exe'
  Write-Host ("installer: {0:N1}MB -> {1}" -f ((Get-Item $inst).Length/1MB), $inst)
} finally { Pop-Location }