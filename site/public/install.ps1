& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    $directory = $null
    $installer = $null
    try {
        if ($env:OS -ne 'Windows_NT') { throw 'Run this command on Windows.' }
        # PROCESSOR_ARCHITEW6432 identifies the native CPU when PowerShell
        # itself is running under Windows emulation.
        $cpu = $env:PROCESSOR_ARCHITEW6432
        if (-not $cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
        $arch = switch ($cpu) {
            'AMD64' { 'x64' }
            default { throw "Unsupported Windows architecture: $cpu" }
        }
        $release = "https://github.com/IMSVAI/libredive/releases/latest/download"
        $name = "libredive-setup-$arch.exe"
        $url = "$release/$name"
        $directory = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid().ToString('N'))
        $null = New-Item -ItemType Directory -Path $directory
        $installer = Join-Path $directory $name
        $sidecar = Join-Path $directory 'SHA256SUMS'
        Write-Host "Downloading libredive for $arch..."
        # On both PowerShell editions, use simple HTTP parsing and follow GitHub release redirects.
        Invoke-WebRequest -UseBasicParsing -MaximumRedirection 5 -TimeoutSec 180 -Uri "$release/SHA256SUMS" -OutFile $sidecar
        $pattern = '^([0-9a-fA-F]{64})  ' + [regex]::Escape($name) + '$'
        $entries = @([IO.File]::ReadAllLines($sidecar) -cmatch $pattern)
        if ($entries.Count -ne 1) {
            throw 'Expected exactly one installer checksum in SHA256SUMS.'
        }
        $expected = $entries[0].Substring(0, 64)
        Invoke-WebRequest -UseBasicParsing -MaximumRedirection 5 -TimeoutSec 180 -Uri $url -OutFile $installer
        if ((Get-FileHash -LiteralPath $installer -Algorithm SHA256).Hash -ne $expected) {
            throw 'The libredive installer checksum does not match. Nothing was installed.'
        }
        # A programmatic download may omit the Internet zone marker. Set it
        # before shell launch so Windows can apply its usual security checks.
        Set-Content -LiteralPath $installer -Stream Zone.Identifier -Encoding ASCII -Value @('[ZoneTransfer]', 'ZoneId=3', "HostUrl=$url")
        if ((Get-Content -LiteralPath $installer -Stream Zone.Identifier) -notcontains 'ZoneId=3') {
            throw 'Windows could not retain the Internet zone marker. Nothing was installed.'
        }
        Write-Host 'Opening the libredive installer...'
        $process = Start-Process -FilePath $installer -Verb Open -Wait -PassThru
        if ($process.ExitCode -ne 0) { throw "The libredive installer exited with code $($process.ExitCode)." }
    } catch {
        Write-Host 'libredive setup stopped. If Windows or your organization blocked it, leave those protections enabled.' -ForegroundColor Yellow
        throw
    } finally {
        if ($directory -and (Test-Path -LiteralPath $directory)) {
            Remove-Item -LiteralPath $directory -Recurse -Force -ErrorAction Continue
        }
    }
}
