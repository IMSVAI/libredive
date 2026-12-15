param([string]$Archive)
$ErrorActionPreference = 'Stop'
$name = 'UltraVNC_1832.zip'
if (!$Archive) {
    $Archive = Join-Path 'E:\Workspace\tools\ultravnc-1832' $name
    if (!(Test-Path -LiteralPath $Archive -PathType Leaf)) {
        $Archive = Join-Path $PSScriptRoot "../../build/$name"
        if (!(Test-Path -LiteralPath $Archive)) {
            Invoke-WebRequest -UseBasicParsing "https://uvnc.eu/download/1800/$name" -OutFile $Archive
        }
    }
}
# The pack command checks SHA-256 on the exact bytes before reading ZIP entries.
(Resolve-Path -LiteralPath $Archive).Path