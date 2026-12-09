param(
    [string]$Version = ""
)

$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($Version)) {
    if ($env:GOLEDGERLY_VERSION) {
        $Version = $env:GOLEDGERLY_VERSION.TrimStart('v', 'V')
    } else {
        $Version = "1.2.0"
    }
} else {
    $Version = $Version.TrimStart('v', 'V')
}

$RepoRoot = $PSScriptRoot
$AssetsDir = Join-Path $RepoRoot "assets"
$IconPath = Join-Path $AssetsDir "goledgerly.ico"
$WebUIDir = Join-Path $RepoRoot "web-ui"
$BackendDir = Join-Path $RepoRoot "backend"
$ServerCmdDir = Join-Path $BackendDir "cmd\server"
$UIDistDest = Join-Path $BackendDir "internal\server\ui_dist"
$DistDir = Join-Path $RepoRoot "dist"
$OutputExe = Join-Path $DistDir "GoLedgerly.exe"
$IssPath = Join-Path $RepoRoot "installer\GoLedgerly.iss"
$SetupExe = Join-Path $DistDir "GoLedgerly-Setup-$Version.exe"

# Ensure local Go and GOPATH\bin are discoverable
$LocalGoBin = Join-Path $env:LOCALAPPDATA "Programs\Go\bin"
if ((Test-Path (Join-Path $LocalGoBin "go.exe")) -and ($env:PATH -notlike "*$LocalGoBin*")) {
    $env:PATH = "$LocalGoBin;$env:PATH"
}
$GoBinDir = Join-Path (& go env GOPATH) "bin"
if ((Test-Path $GoBinDir) -and ($env:PATH -notlike "*$GoBinDir*")) {
    $env:PATH = "$GoBinDir;$env:PATH"
}

Write-Host "[1/7] Verifying toolchain..."
$goCmd = Get-Command go -ErrorAction SilentlyContinue
if (-not $goCmd) { throw "Go is not installed or not in PATH." }
$nodeCmd = Get-Command node -ErrorAction SilentlyContinue
if (-not $nodeCmd) { throw "Node.js is not installed or not in PATH." }
$npmCmd = Get-Command npm.cmd -ErrorAction SilentlyContinue
if (-not $npmCmd) { $npmCmd = Get-Command npm -ErrorAction SilentlyContinue }
if (-not $npmCmd) { throw "npm is not installed or not in PATH." }
Write-Host "  Go:   $(& go version)"
Write-Host "  Node: $(& node -v)"

Write-Host "[2/7] Generating/verifying brand icon (assets/goledgerly.ico)..."
Push-Location $BackendDir
try {
    if (-not (Test-Path $IconPath)) {
        & go run ./cmd/genicon -out $IconPath
        if ($LASTEXITCODE -ne 0) { throw "genicon failed with exit code $LASTEXITCODE" }
    }
    Copy-Item -Path $IconPath -Destination (Join-Path $ServerCmdDir "goledgerly.ico") -Force
} finally {
    Pop-Location
}

Write-Host "[3/7] Generating Windows .syso version & icon resources..."
$govi = Get-Command goversioninfo -ErrorAction SilentlyContinue
if (-not $govi) {
    Push-Location $BackendDir
    try {
        & go install github.com/josephspurrier/goversioninfo/cmd/goversioninfo@latest
        if ($LASTEXITCODE -ne 0) { throw "failed to install goversioninfo" }
    } finally {
        Pop-Location
    }
    $govi = Get-Command goversioninfo -ErrorAction SilentlyContinue
}
Push-Location $ServerCmdDir
try {
    & $govi.Source -64 -o "resource_windows_amd64.syso" "versioninfo.json"
    if ($LASTEXITCODE -ne 0) { throw "goversioninfo failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}

Write-Host "[4/7] Building React production frontend..."
Push-Location $WebUIDir
try {
    if (-not (Test-Path (Join-Path $WebUIDir "node_modules"))) {
        & $npmCmd.Source install
        if ($LASTEXITCODE -ne 0) { throw "npm install failed with exit code $LASTEXITCODE" }
    }
    & $npmCmd.Source run build
    if ($LASTEXITCODE -ne 0) { throw "npm run build failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}
$IndexHtml = Join-Path $WebUIDir "dist\index.html"
if (-not (Test-Path $IndexHtml)) {
    throw "Frontend build did not produce $IndexHtml"
}

Write-Host "[5/7] Syncing web-ui/dist -> backend/internal/server/ui_dist..."
if (-not (Test-Path $UIDistDest)) {
    New-Item -ItemType Directory -Force -Path $UIDistDest | Out-Null
}
Get-ChildItem -Path $UIDistDest -Force | Where-Object { $_.Name -ne ".gitkeep" } | Remove-Item -Recurse -Force
Copy-Item -Path (Join-Path $WebUIDir "dist\*") -Destination $UIDistDest -Recurse -Force
if (-not (Test-Path (Join-Path $UIDistDest "index.html"))) {
    throw "Failed to copy index.html into $UIDistDest"
}

Write-Host "[6/7] Compiling GoLedgerly.exe (Windows AMD64 GUI, CGO_ENABLED=0)..."
if (-not (Test-Path $DistDir)) {
    New-Item -ItemType Directory -Force -Path $DistDir | Out-Null
}
Push-Location $BackendDir
try {
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    & go build -ldflags="-s -w -H=windowsgui -X goledgerly/internal/config.AppVersion=$Version" -o $OutputExe ./cmd/server
    if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
} finally {
    Remove-Item Env:GOOS -ErrorAction SilentlyContinue
    Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
    Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Pop-Location
}

if (-not (Test-Path $OutputExe) -or ((Get-Item $OutputExe).Length -le 0)) {
    throw "Expected output executable missing or empty at $OutputExe"
}
$exeSizeMB = [math]::Round((Get-Item $OutputExe).Length / 1MB, 2)

Write-Host "[7/7] Checking for Inno Setup 6 compiler..."
$isccCandidates = @(
    "C:\Program Files (x86)\Inno Setup 6\ISCC.exe",
    "C:\Program Files\Inno Setup 6\ISCC.exe"
)
$iscc = $isccCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1

if ($iscc) {
    Write-Host "  Found ISCC: $iscc"
    & $iscc "/DMyAppVersion=$Version" $IssPath
    if ($LASTEXITCODE -ne 0) { throw "Inno Setup compilation failed with exit code $LASTEXITCODE" }
    Write-Host ""
    Write-Host "Packaging complete! (version $Version)" -ForegroundColor Green
    Write-Host "  Executable: $OutputExe ($exeSizeMB MB)"
    Write-Host "  Installer:  $SetupExe"
} else {
    Write-Host ""
    Write-Host "Executable build succeeded! (version $Version)" -ForegroundColor Green
    Write-Host "  Executable: $OutputExe ($exeSizeMB MB)"
    Write-Host ""
    Write-Host "Inno Setup 6 (ISCC.exe) was not found. To build GoLedgerly-Setup-$Version.exe:" -ForegroundColor Yellow
    Write-Host "  1. Install Inno Setup 6 from https://jrsoftware.org/isdl.php"
    Write-Host "  2. Re-run: powershell -ExecutionPolicy Bypass -File .\build.ps1 -Version $Version"
}
