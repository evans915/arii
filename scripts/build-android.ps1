param(
    [switch]$Release,
    [switch]$Emulator,
    [switch]$Install,
    [string]$Version
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

function Invoke-Step($what, [scriptblock]$cmd) {
    Write-Host "==> $what" -ForegroundColor Cyan
    & $cmd
    if ($LASTEXITCODE -ne 0) { throw "$what failed (exit $LASTEXITCODE)" }
}

$env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')
if (-not $env:ANDROID_HOME) { $env:ANDROID_HOME = [Environment]::GetEnvironmentVariable('ANDROID_HOME', 'User') }
if (-not $env:ANDROID_HOME) { $env:ANDROID_HOME = Join-Path $env:LOCALAPPDATA 'Android\Sdk' }
if (-not (Test-Path $env:ANDROID_HOME)) { throw "Android SDK not found at $env:ANDROID_HOME (set ANDROID_HOME)" }
if (-not $env:ANDROID_NDK_HOME) { $env:ANDROID_NDK_HOME = [Environment]::GetEnvironmentVariable('ANDROID_NDK_HOME', 'User') }
if (-not $env:ANDROID_NDK_HOME) {
    $ndk = Get-ChildItem (Join-Path $env:ANDROID_HOME 'ndk') -Directory -ErrorAction SilentlyContinue | Sort-Object Name | Select-Object -Last 1
    if (-not $ndk) { throw "Android NDK not found (sdkmanager `"ndk;<version>`" or set ANDROID_NDK_HOME)" }
    $env:ANDROID_NDK_HOME = $ndk.FullName
}
if (-not $env:JAVA_HOME) { $env:JAVA_HOME = [Environment]::GetEnvironmentVariable('JAVA_HOME', 'Machine') }
if (-not $env:JAVA_HOME) { $env:JAVA_HOME = [Environment]::GetEnvironmentVariable('JAVA_HOME', 'User') }
if (-not $env:JAVA_HOME) { throw 'JAVA_HOME is not set (install a JDK 21)' }

Push-Location $root
try {
    New-Item -ItemType Directory -Force android\app\libs, build\bin | Out-Null
    if ($Version) { Invoke-Step "Setting version $Version" { node scripts/set-version.mjs $Version } }

    Invoke-Step 'Installing gobind' { go install golang.org/x/mobile/cmd/gobind }
    $env:Path = "$(go env GOPATH)\bin;$env:Path"
    $targets = 'android/arm64,android/arm'
    if ($Emulator) { $targets += ',android/amd64' }
    Invoke-Step "Building Go core (gomobile bind: $targets)" {
        go tool gomobile bind -target $targets -androidapi 24 `
            -javapkg app.arii.core -trimpath -ldflags '-s -w' -o android\app\libs\arii.aar ./mobile
    }

    Push-Location frontend
    try {
        Invoke-Step 'Building web UI' { npm.cmd run build }
        Invoke-Step 'Syncing web UI into Android project' { npx.cmd cap sync android }
    } finally { Pop-Location }

    $task = if ($Release) { 'assembleRelease' } else { 'assembleDebug' }
    # Reusing an old APK can leave MBs of empty space in it.
    foreach ($dir in 'outputs\apk', 'intermediates\incremental\packageDebug', 'intermediates\incremental\packageRelease') {
        $path = Join-Path 'android\app\build' $dir
        if (Test-Path $path) { Remove-Item -Recurse -Force $path }
    }
    Push-Location android
    try { Invoke-Step "Building APK ($task)" { .\gradlew.bat $task --console=plain -q } }
    finally { Pop-Location }

    if ($Release) {
        $apk = 'android\app\build\outputs\apk\release\app-release-unsigned.apk'
        $out = 'build\bin\arii-release-unsigned.apk'
    } else {
        $apk = 'android\app\build\outputs\apk\debug\app-debug.apk'
        $out = 'build\bin\arii-debug.apk'
    }
    Copy-Item $apk $out -Force
    Write-Host "==> $out ($([math]::Round((Get-Item $out).Length / 1MB, 1)) MB)" -ForegroundColor Green

    if ($Install) { Invoke-Step 'Installing on device' { adb install -r $out } }
} finally { Pop-Location }
