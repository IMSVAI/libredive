# Embedded in the GUI. Paths are passed as data, never interpolated into code.
$ErrorActionPreference = 'Stop'
$dir = $env:LIBREDIVE_DIR
$app = Join-Path $dir 'libredive.exe'
$remove = Join-Path $dir 'libredive-remove.exe'
$key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\libredive'
$command = '"' + $remove + '" --uninstall'
if ((Test-Path -LiteralPath $key) -and ((Get-ItemProperty -LiteralPath $key).UninstallString -ne $command)) {
    throw 'Another application owns the libredive uninstall entry.'
}
$icon = Join-Path $dir 'libredive.ico'
$previousIcons = @{}
$ws = New-Object -ComObject WScript.Shell
$links = foreach ($folder in 'Programs','DesktopDirectory') {
    if ($env:LIBREDIVE_ACTION -eq 'install' -and (($folder -eq 'Programs' -and $env:LD_NO_START -eq 'true') -or ($folder -eq 'DesktopDirectory' -and $env:LD_NO_DESKTOP -eq 'true'))) { continue }
    $base = [Environment]::GetFolderPath($folder, 'Create')
    if (!$base) { throw "Cannot locate $folder" }
    $path = Join-Path $base 'libredive.lnk'
    $link = $ws.CreateShortcut($path)
    if (Test-Path -LiteralPath $path) {
        if ($link.TargetPath -ne $app -or $link.Arguments) {
            if ($env:LIBREDIVE_ACTION -eq 'install') { throw "Shortcut in use: $path" }
            continue
        }
        if ($env:LIBREDIVE_ACTION -eq 'remove') { Remove-Item -LiteralPath $path }
        if ($env:LIBREDIVE_ACTION -eq 'install') {
            $previousIcons[$path] = $link.IconLocation
            $link
        }
    } else { $link }
}
if ($env:LIBREDIVE_ACTION -eq 'install') {
    $fresh = !(Test-Path -LiteralPath $key)
    try {
        foreach ($link in $links) {
            if (!$previousIcons.ContainsKey($link.FullName)) {
                $link.TargetPath = $app
                $link.WorkingDirectory = $dir
            }
            $link.IconLocation = "$icon,0"
            $link.Save()
        }
        if ($fresh) { [void](New-Item -Path $key -Force) }
        $values = @{DisplayName='libredive'; DisplayVersion=$env:LD_VERSION; DisplayIcon=$app; InstallLocation=$dir; UninstallString=$command}
        foreach ($item in $values.GetEnumerator()) {
            Set-ItemProperty -LiteralPath $key -Name $item.Key -Value $item.Value
        }
    } catch {
        foreach ($link in $links) {
            if ($previousIcons.ContainsKey($link.FullName)) {
                $link.IconLocation = $previousIcons[$link.FullName]
                $link.Save()
            } else {
                Remove-Item -LiteralPath $link.FullName -ErrorAction SilentlyContinue
            }
        }
        if ($fresh) { Remove-Item -LiteralPath $key -ErrorAction SilentlyContinue }
        throw
    }
} elseif ($env:LIBREDIVE_ACTION -eq 'remove') {
    # The running remover is locked. Wait in a separate process and verify
    # both files again in case setup has been rerun in the meantime.
    $env:LD_RECEIPT = Join-Path $dir '.libredive-files.json'
    $env:LD_EXE = $remove
    $env:LD_HASH = (Get-FileHash -LiteralPath $remove).Hash
    $env:LD_RECORD = (Get-FileHash -LiteralPath $env:LD_RECEIPT).Hash
    $cleanup = {
        $ErrorActionPreference = 'Stop'
        Wait-Process -Id $env:LD_PID -ErrorAction SilentlyContinue
        if ((Get-FileHash -LiteralPath $env:LD_EXE).Hash -eq $env:LD_HASH -and
            (Get-FileHash -LiteralPath $env:LD_RECEIPT).Hash -eq $env:LD_RECORD) {
            [IO.File]::Delete($env:LD_EXE)
            [IO.File]::Delete($env:LD_RECEIPT)
            [IO.Directory]::Delete($env:LIBREDIVE_DIR, $false)
        }
    }
    if (Test-Path -LiteralPath $key) { Remove-Item -LiteralPath $key }
    Start-Process -FilePath (Join-Path $PSHOME 'powershell.exe') -WorkingDirectory $env:SystemRoot -WindowStyle Hidden -ArgumentList @('-NoProfile','-NonInteractive','-Command',$cleanup.ToString())
}