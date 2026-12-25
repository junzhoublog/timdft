# TIMDFT 本地构建入口：使用工作区 .temp\build-tools，不依赖全局 Go/Wails3/NSIS。
# 用法：
#   powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Check
#   powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target exe
#   powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target installer
#   powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target all
[CmdletBinding()]
param(
    [ValidateSet('exe', 'installer', 'all')]
    [string]$Target = 'all',
    [string]$Version = '',
    [switch]$Check
)

$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
$tools = Join-Path $root '.temp\build-tools'
$goRoot = Join-Path $tools 'go1.26.12\go'
$go = Join-Path $goRoot 'bin\go.exe'
$wails = Join-Path $tools 'bin\wails3.exe'
$makensis = Join-Path $tools 'NSISPortable\App\NSIS\makensis.exe'
$exe = Join-Path $root 'bin\TIMDFT.exe'
$wiresharkEmbed = Join-Path $root 'build\wireshark-mcp\wireshark-mcp.exe'
$installer = Join-Path $root 'bin\TIMDFT-amd64-installer.exe'
$nsisScript = Join-Path $root 'build\windows\nsis\project.nsi'
$webview2 = Join-Path $root 'build\windows\nsis\MicrosoftEdgeWebview2Setup.exe'
$needBuild = $Target -eq 'exe' -or $Target -eq 'all'
$needInstaller = $Target -eq 'installer' -or $Target -eq 'all'

function Assert-File([string]$Path, [string]$Hint) {
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        throw "Missing: $Path`n$Hint"
    }
}

function Invoke-Native([string]$FilePath, [string[]]$Arguments, [string]$WorkingDirectory) {
    Push-Location $WorkingDirectory
    try {
        & $FilePath @Arguments
        if ($LASTEXITCODE -ne 0) {
            throw "Command failed ($LASTEXITCODE): $FilePath $($Arguments -join ' ')"
        }
    } finally {
        Pop-Location
    }
}

function Write-Artifact([string]$Path) {
    $item = Get-Item -LiteralPath $Path
    $hash = Get-FileHash -LiteralPath $Path -Algorithm SHA256
    Write-Host ("ARTIFACT: {0}" -f $item.FullName)
    Write-Host ("SIZE: {0} bytes; SHA256: {1}" -f $item.Length, $hash.Hash.ToLowerInvariant())
}

Assert-File (Join-Path $root 'build\windows\info.json') 'Run from the TIMDFT project root.'
$info = Get-Content -LiteralPath (Join-Path $root 'build\windows\info.json') -Raw | ConvertFrom-Json
if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = [string]$info.fixed.product_version
}
if ([string]::IsNullOrWhiteSpace($Version)) {
    throw 'Version is empty; pass -Version explicitly.'
}

if ($needBuild) {
    Assert-File $go 'Go toolchain is not installed in the workspace. Expected .temp\build-tools\go1.26.12\go.'
    Assert-File $wails 'Wails3 is not installed in the workspace. Expected .temp\build-tools\bin\wails3.exe.'
    Assert-File (Join-Path $root 'runtime\node\node.exe') 'Assemble runtime\node before a production build.'
    Assert-File (Join-Path $root 'runtime\node\node_modules\npm\bin\npm-cli.js') 'The embedded npm runtime is incomplete.'

    $nodeHome = Join-Path $env:USERPROFILE '.local\share\TeleAgent\runtimes\node'
    if (-not (Test-Path -LiteralPath (Join-Path $nodeHome 'node.exe') -PathType Leaf)) {
        $nodeCommand = Get-Command node.exe -CommandType Application -ErrorAction SilentlyContinue
        if ($nodeCommand) {
            $nodeHome = Split-Path $nodeCommand.Source -Parent
        }
    }
    Assert-File (Join-Path $nodeHome 'node.exe') 'Node.js 20+ was not found in TeleAgent runtime or PATH.'
    Assert-File (Join-Path $nodeHome 'npm.cmd') 'npm.cmd was not found beside node.exe.'

    $env:GOROOT = $goRoot
    $env:GOPATH = Join-Path $tools 'gopath'
    $env:GOBIN = Join-Path $tools 'bin'
    $env:GOMODCACHE = Join-Path $tools 'gomodcache'
    $env:GOCACHE = Join-Path $tools 'gocache'
    $env:GOTMPDIR = Join-Path $tools 'gotmp'
    $env:TEMP = $env:GOTMPDIR
    $env:TMP = $env:GOTMPDIR
    $env:GOPROXY = 'https://goproxy.cn,direct'
    $env:npm_config_cache = Join-Path $tools 'npm-cache'
    @($env:GOPATH, $env:GOBIN, $env:GOMODCACHE, $env:GOCACHE, $env:GOTMPDIR, $env:npm_config_cache) | ForEach-Object {
        New-Item -ItemType Directory -Force -Path $_ | Out-Null
    }
    $env:PATH = "$goRoot\bin;$tools\bin;$nodeHome;$env:PATH"
}

if ($needInstaller) {
    Assert-File $makensis 'NSIS is not installed in the workspace. Expected .temp\build-tools\NSISPortable\App\NSIS\makensis.exe.'
    Assert-File $exe 'Build TIMDFT.exe first, or use -Target all.'
    Assert-File $nsisScript 'NSIS project script is missing.'
    Assert-File $webview2 'WebView2 bootstrapper is missing.'
    $exeVersion = (Get-Item -LiteralPath $exe).VersionInfo.ProductVersion
    if ($exeVersion -and $exeVersion -ne $Version) {
        throw "TIMDFT.exe version $exeVersion does not match requested installer version $Version."
    }
}

# Native tools may write normal progress to stderr; use Continue and explicit exit-code checks.
$ErrorActionPreference = 'Continue'
if ($needBuild) {
    Invoke-Native $go @('version') $root
    Invoke-Native $wails @('version') $root
}
if ($needInstaller) {
    Invoke-Native $makensis @('/VERSION') (Join-Path $root 'build\windows\nsis')
}

if ($Check) {
    Write-Host "LOCAL_BUILD_OK target=$Target version=$Version"
    Write-Host "GOROOT=$goRoot"
    Write-Host "WAILS3=$wails"
    Write-Host "MAKENSIS=$makensis"
    return
}

if ($needBuild) {
    Invoke-Native $wails @('task', 'common:update:build-assets', "VERSION=$Version") $root
    $buildStart = Get-Date
    Invoke-Native $wails @('build', "VERSION=$Version") $root
    if (-not (Test-Path -LiteralPath $exe -PathType Leaf) -or (Get-Item -LiteralPath $exe).LastWriteTime -lt $buildStart) {
        throw 'TIMDFT.exe was not refreshed; refusing to use a stale binary.'
    }
    Assert-File $wiresharkEmbed 'The embedded wireshark-mcp helper was not built. Expected build\wireshark-mcp\wireshark-mcp.exe.'
    if ((Get-Item $wiresharkEmbed).LastWriteTime -lt $buildStart) {
        throw 'Embedded wireshark-mcp helper was not refreshed; refusing to package a stale payload.'
    }
    Write-Artifact $exe
}

if ($needInstaller) {
    $installerStart = Get-Date
    Invoke-Native $makensis @("-DARG_WAILS_AMD64_BINARY=$exe", "-DVERSION=$Version", 'project.nsi') (Join-Path $root 'build\windows\nsis')
    if (-not (Test-Path -LiteralPath $installer -PathType Leaf) -or (Get-Item -LiteralPath $installer).LastWriteTime -lt $installerStart) {
        throw 'TIMDFT installer was not refreshed.'
    }
    Write-Artifact $installer
}
