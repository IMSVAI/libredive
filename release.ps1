# Port of imrs tools/hub.py publish/promote/list. No rebuild during promotion.
[CmdletBinding(SupportsShouldProcess)]
param([Parameter(Mandatory)][ValidateSet('publish','promote','list')][string]$Action,
      [string]$Version)
$ErrorActionPreference = 'Stop'
$repo = 'IMSVAI/libredive'
function Invoke-GitHubRelease {
    & gh @args --repo $repo
    if ($LASTEXITCODE) { throw 'GitHub release command failed' }
}
Push-Location $PSScriptRoot
$tempDir = $null
try {
    if ($Action -eq 'list') { Invoke-GitHubRelease release list --limit 100; return }
    if ($Action -eq 'publish') {
        $meta = Get-Content build/VERSION -Raw | ConvertFrom-Json
        if (!$meta.clean -or $meta.commit -ne (git rev-parse HEAD) -or (git status --porcelain) -or $LASTEXITCODE) { throw 'Build from a clean matching commit first' }
        $Version = $meta.version
        $commit = $meta.commit
        $notes = "libredive-build: $($meta.builtAt)"
        $tag = "nightly-$Version"
        $flags = @('--prerelease','--latest=false')
        $source = 'build/UltraVNC-1.8.3.2-source.zip'
        if (!(Test-Path $source)) {
            curl.exe -fsSL https://codeload.github.com/ultravnc/UltraVNC/zip/c757708e83b6c8249a1cdc9b9c0427c4e72f1c21 -o $source
            if ($LASTEXITCODE) { throw 'UltraVNC source download failed' }
        }
        if ((Get-FileHash $source).Hash -ne 'F6C0B6D86566EAB8CB6AF1B74DC3F0856E303C98ACA09E16FFD049E7A09DB329') { throw 'Invalid UltraVNC source' }
        Copy-Item third_party/whisper/LICENSE.txt build/whisper.cpp-LICENSE.txt -Force -WhatIf:$false
        $paths = @('build/libredive-setup-x64.exe','build/setup-x64/libredive.exe','build/SHA256SUMS',$source,'build/whisper.cpp-LICENSE.txt')
        if ((Get-FileHash $paths[2]).Hash -ne $meta.sums) { throw 'Changed checksum manifest' }
    } else {
        if ($Version -cnotmatch '^[0-9]{6}-[a-f0-9]{7,40}$') { throw 'Specify -Version yymmdd-hash' }
        $from = "nightly-$Version"
        $nightly = gh api "repos/$repo/releases/tags/$from" | ConvertFrom-Json
        if ($nightly.tag_name -cne $from -or $nightly.draft -or !$nightly.prerelease) { throw 'Expected published nightly' }
        $commit = $nightly.target_commitish
        $notes = $nightly.body
        $tag = "stable-$Version"
        $flags = @('--latest')
        $tempDir = New-Item -Type Directory -Path ("build/promote-" + [guid]::NewGuid()) -WhatIf:$false
        $paths = foreach ($name in 'libredive-setup-x64.exe','libredive.exe','SHA256SUMS','UltraVNC-1.8.3.2-source.zip','whisper.cpp-LICENSE.txt') {
            Invoke-GitHubRelease release download $from --pattern $name --dir $tempDir.FullName | Out-Host
            $path = Join-Path $tempDir.FullName $name
            $asset = @($nightly.assets | Where-Object name -CEQ $name)
            if ($asset.Count -ne 1 -or $asset[0].digest -ne "sha256:$((Get-FileHash $path).Hash)") { throw "Invalid digest for $name" }
            $path
        }
    }
    if ($Version -cnotmatch '^[0-9]{6}-[a-f0-9]{7,40}$' -or $commit -cnotmatch '^[a-f0-9]{40}$' -or !$commit.StartsWith($Version.Substring(7)) -or $notes -cnotmatch '^libredive-build: [1-9][0-9]+$') { throw 'Invalid release identity' }
    $lines = @(Get-Content -LiteralPath $paths[2])
    if ($lines.Count -ne 2) { throw 'Invalid checksum manifest' }
    foreach ($i in 0,1) {
        $want = (Get-FileHash -LiteralPath $paths[$i]).Hash.ToLowerInvariant() + '  ' + [IO.Path]::GetFileName($paths[$i])
        if ($lines[$i] -cne $want) { throw "Checksum mismatch for $($paths[$i])" }
    }
    if ($PSCmdlet.ShouldProcess("$repo/$tag",'Publish verified binaries')) {
        Invoke-GitHubRelease release create $tag @paths --target $commit --title "libredive $tag" --notes $notes @flags
    }
} finally {
    if ($tempDir) {
        foreach ($name in 'libredive-setup-x64.exe','libredive.exe','SHA256SUMS','UltraVNC-1.8.3.2-source.zip','whisper.cpp-LICENSE.txt') {
            $file = Join-Path $tempDir.FullName $name
            if (Test-Path -LiteralPath $file) { Remove-Item -LiteralPath $file -WhatIf:$false }
        }
        [IO.Directory]::Delete($tempDir.FullName)
    }
    Pop-Location
}
