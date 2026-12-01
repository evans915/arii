$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

function Refresh-Path {
    $env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' +
                [Environment]::GetEnvironmentVariable('Path', 'User')
    $goBin = Join-Path $env:USERPROFILE 'go\bin'
    if ($env:Path -notlike "*$goBin*") { $env:Path += ";$goBin" }
}

function Ensure-Tool($command, $wingetId, $label) {
    if (Get-Command $command -ErrorAction SilentlyContinue) {
        Write-Host "[ok]   $label already installed" -ForegroundColor Green
        return
    }
    Write-Host "[get]  Installing $label ($wingetId)..." -ForegroundColor Yellow
    winget install --id $wingetId -e --silent --accept-source-agreements --accept-package-agreements
    if ($LASTEXITCODE -ne 0) { throw "winget failed to install $label" }
    Refresh-Path
}

Refresh-Path
if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
    throw 'winget not found. Install "App Installer" from the Microsoft Store, then re-run.'
}

Ensure-Tool go   'GoLang.Go'         'Go'
Ensure-Tool node 'OpenJS.NodeJS.LTS' 'Node.js LTS'
Ensure-Tool make 'ezwinports.make'   'GNU Make'
if (-not (Test-Path "${env:ProgramFiles(x86)}\NSIS\makensis.exe") -and -not (Get-Command makensis -ErrorAction SilentlyContinue)) {
    Ensure-Tool makensis 'NSIS.NSIS' 'NSIS (installer builder)'
    $nsis = "${env:ProgramFiles(x86)}\NSIS"
    if (Test-Path $nsis) {
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        if ($userPath -notlike "*$nsis*") { [Environment]::SetEnvironmentVariable('Path', "$userPath;$nsis", 'User') }
        $env:Path += ";$nsis"
    }
} else { Write-Host '[ok]   NSIS already installed' -ForegroundColor Green }

$goBin = Join-Path $env:USERPROFILE 'go\bin'
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if ($userPath -notlike "*$goBin*") { [Environment]::SetEnvironmentVariable('Path', "$userPath;$goBin", 'User') }

$wailsOk = $false
if (Get-Command wails3 -ErrorAction SilentlyContinue) { $wailsOk = [bool]((wails3 version) -match 'v3\.1\.0') }
if (-not $wailsOk) {
    Write-Host '[get]  Installing Wails CLI v3.1.0...' -ForegroundColor Yellow
    go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
    if ($LASTEXITCODE -ne 0) { throw 'go install wails3 failed' }
} else { Write-Host '[ok]   Wails CLI already installed' -ForegroundColor Green }

Write-Host "`n== Versions ==" -ForegroundColor Cyan
go version; node --version; npm --version; wails3 version

Write-Host "`n== Dependencies ==" -ForegroundColor Cyan
go mod tidy;                       if ($LASTEXITCODE -ne 0) { throw 'go mod tidy failed' }
Push-Location frontend; npm install; $rc = $LASTEXITCODE; Pop-Location
if ($rc -ne 0) { throw 'npm install failed' }

Write-Host "`n== Tests ==" -ForegroundColor Cyan
go test -count=1 ./internal/... ./mobile/...;   if ($LASTEXITCODE -ne 0) { throw 'tests failed' }

Write-Host "`n== wails3 doctor ==" -ForegroundColor Cyan
wails3 doctor

Write-Host "`n== Build (Windows x64 + ARM64, NSIS installers) ==" -ForegroundColor Cyan
foreach ($arch in 'amd64', 'arm64') {
    wails3 package GOARCH=$arch
    if ($LASTEXITCODE -ne 0) { throw "wails3 package ($arch) failed" }
}

Get-ChildItem build\bin | Format-Table Name, Length
Write-Host "`nDone. Run 'wails3 task dev' for live reload, or launch build\bin\arii-amd64.exe." -ForegroundColor Green
Write-Host 'Open a NEW terminal afterwards so the updated PATH is picked up everywhere.' -ForegroundColor DarkGray
