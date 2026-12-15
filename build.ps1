# Run from a Windows x64 PowerShell session with Go and Git on PATH.
param([string]$Archive, [string]$WhisperArchive)
$ErrorActionPreference = 'Stop'
function Invoke-GoBuildStep {
    & go @args
    if ($LASTEXITCODE) { throw "Go step failed: $args" }
}
Push-Location $PSScriptRoot
$old = @{}
foreach ($key in 'GOOS','GOARCH','CGO_ENABLED','GOWORK') {
    $old[$key] = [Environment]::GetEnvironmentVariable($key)
}
$setup = 'cmd/libredive-setup'
$payload = "$setup/payload.zip"
$resource = "$setup/setup_windows_amd64.syso"
$bin = 'build/setup-x64'
$output = 'build/libredive-setup-x64.exe'
$created = $false
try {
    if (!(Get-Command node.exe -ErrorAction SilentlyContinue) -or !(Get-Command npm.cmd -ErrorAction SilentlyContinue)) {
        throw 'Node.js and npm are required to build the web UI. Install Node.js and add it to PATH.'
    }
    $commit = git rev-parse HEAD
    if ($LASTEXITCODE -or $commit -notmatch '^[a-f0-9]{40}$') { throw 'A Git checkout is required for versioning' }
    $short = git rev-parse --short HEAD
    $now = [DateTimeOffset]::UtcNow
    $version = $now.ToOffset([TimeSpan]::FromHours(9)).ToString('yyMMdd', [Globalization.CultureInfo]::InvariantCulture) + '-' + $short
    $stamp = $now.ToUnixTimeSeconds()
    $clean = !(git status --porcelain)
    if ($LASTEXITCODE) { throw 'Cannot inspect checkout' }
    Push-Location web
    try {
        npm.cmd ci
        if ($LASTEXITCODE) { throw 'web: npm ci failed' }
        npm.cmd run build
        if ($LASTEXITCODE) { throw 'web: npm run build failed' }
    } finally { Pop-Location }
    $env:GOOS='windows'
    $env:GOARCH='amd64'
    $env:CGO_ENABLED='0'
    $env:GOWORK='off'
    if ((Test-Path $payload) -or (Test-Path $resource)) { throw 'Setup build in progress or stale generated files' }
    if (!(Test-Path third_party/paddock/go.mod)) {
        git submodule update --init -- third_party/paddock
        if ($LASTEXITCODE) { throw 'Cannot initialize paddock' }
    }
    $rev = git -C third_party/paddock rev-parse HEAD
    if ($rev -ne 'fb8a03b89f59faf07d1d0580410935e4e828fdb5') { throw 'Unexpected paddock revision' }
    if (git -C third_party/paddock status --porcelain) { throw 'Dirty paddock checkout' }
    [void](New-Item -ItemType Directory -Force $bin)
    $whisper = & ./third_party/whisper/fetch.ps1 -Archive $WhisperArchive
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File ./third_party/whisper/vulkan.ps1 -Destination "$bin/whisper/vulkan"
    if ($LASTEXITCODE) { throw 'Vulkan runtime build failed' }
    $zip = & ./third_party/ultravnc/fetch.ps1 -Archive $Archive
    Invoke-GoBuildStep build -trimpath -buildvcs=false "-ldflags=-s -w -H windowsgui -X github.com/IMSVAI/libredive/internal/updater.Version=$version -X github.com/IMSVAI/libredive/internal/updater.BuiltAt=$stamp" -o "$bin/libredive.exe" ./cmd/libredive
    Invoke-GoBuildStep -C third_party/paddock build -trimpath -buildvcs=false '-ldflags=-s -w' -o "../../$bin/paddock.exe" ./cmd/paddock
    $created = $true
    Invoke-GoBuildStep run "./$setup/internal/pack" $zip $bin $payload $whisper
    Invoke-GoBuildStep run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico "$setup/icon.ico" -manifest "$setup/setup.manifest" -o $resource
    Invoke-GoBuildStep build -trimpath -buildvcs=false "-ldflags=-s -w -H windowsgui -X main.version=$version" -o "$bin/setup.exe" "./$setup"
    Invoke-GoBuildStep run "./$setup/internal/pack" $zip $bin $payload $whisper "$bin/setup.exe"
    Move-Item -LiteralPath "$bin/setup.exe" -Destination $output -Force
    $sums = foreach ($file in $output,"$bin/libredive.exe") {
        (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + [IO.Path]::GetFileName($file)
    }
    Set-Content build/SHA256SUMS -Encoding Ascii -Value $sums
    @{version=$version; commit=$commit; builtAt=$stamp; clean=$clean; sums=(Get-FileHash build/SHA256SUMS).Hash} |
        ConvertTo-Json | Set-Content build/VERSION -Encoding Ascii
    Write-Host "Version $version"
} finally {
    if ($created) {
        foreach ($file in $payload,$resource) {
            if (Test-Path -LiteralPath $file) { Remove-Item -LiteralPath $file }
        }
    }
    foreach ($key in $old.Keys) { [Environment]::SetEnvironmentVariable($key,$old[$key]) }
    Pop-Location
}