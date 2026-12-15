param([string]$Archive)
$ErrorActionPreference = 'Stop'
if (!$Archive) {
    $Archive = Join-Path $PSScriptRoot '../../build/whisper-b5907-x64.zip'
    if (!(Test-Path -LiteralPath $Archive)) {
        $part = "$Archive.$PID.part"
        try {
            Invoke-WebRequest -UseBasicParsing 'https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-bin-x64.zip' -OutFile $part
            if ((Get-FileHash -LiteralPath $part).Hash -ne 'ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b') { throw 'Whisper SHA-256 mismatch' }
            Move-Item -LiteralPath $part -Destination $Archive
        } finally {
            if (Test-Path -LiteralPath $part) { Remove-Item -LiteralPath $part }
        }
    }
}
(Resolve-Path -LiteralPath $Archive).Path
