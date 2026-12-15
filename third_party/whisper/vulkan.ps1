param([Parameter(Mandatory)][string]$Destination,
      [string]$Cache)
$ErrorActionPreference = 'Stop'
# Resolve after parameter binding and normalize before New-Item on Windows PowerShell.
if (!$Cache) {
    $Cache = [IO.Path]::GetFullPath("$PSScriptRoot\..\..\..\tools\whisper-b5907")
}
$dest = [IO.Path]::GetFullPath((Join-Path $PWD $Destination))
[void](New-Item -ItemType Directory -Force $Cache)
Set-Location $Cache
function Get-PinnedFile($file,$url,$sha) {
    if (!(Test-Path $file)) {
        curl.exe -fLsS --retry 2 $url -o "$file.partial"
        if ($LASTEXITCODE -or (Get-FileHash "$file.partial").Hash -ne $sha) { throw "Download failed: $file" }
        Move-Item -LiteralPath "$file.partial" -Destination $file
    }
    if ((Get-FileHash $file).Hash -ne $sha) { throw "Checksum failed: $file" }
}
Get-PinnedFile source.zip https://codeload.github.com/ggml-org/whisper.cpp/zip/refs/tags/b5907 C4ADA18A578EF5E40B71737088182E0BAE6249B46FC84E4634D1A582D7A687C3
Get-PinnedFile sdk.exe https://sdk.lunarg.com/sdk/download/1.4.363.1/windows/vulkansdk-windows-X64-1.4.363.1.exe c02932bd9a968b22d404536108adaacac908c081cd6b0113f5bfefc523dd0a6a
tar.exe -xf source.zip
if ($LASTEXITCODE) { throw 'Source extraction failed' }
# Exact Bin, Include and Lib 7z segments of the pinned Qt installer.
# Never execute the installer or register system environment variables.
if (!(Test-Path sdk/.extracted)) {
    [void](New-Item -ItemType Directory -Force sdk)
    $stream = [IO.File]::OpenRead("$PWD\sdk.exe")
    try {
        foreach ($part in @(@(34765651,169636880),@(238792439,1994543),@(240787022,61453879))) {
            $stream.Position = $part[0]
            $remaining = $part[1]
            $buffer = New-Object byte[] 1048576
            $out = [IO.File]::Create("$PWD\component.7z")
            try {
                while ($remaining -gt 0) {
                    $n = $stream.Read($buffer,0,[Math]::Min($remaining,$buffer.Length))
                    if (!$n) { throw 'Incomplete SDK' }
                    $out.Write($buffer,0,$n)
                    $remaining -= $n
                }
            } finally { $out.Dispose() }
            tar.exe -xf component.7z -C sdk
            if ($LASTEXITCODE) { throw 'SDK extraction failed' }
            Remove-Item -LiteralPath component.7z
        }
        Set-Content sdk/.extracted '1.4.363.1'
    } finally { $stream.Dispose() }
}
$vs = 'C:\Program Files (x86)\Microsoft Visual Studio\18\BuildTools'
$vc = Join-Path $vs 'VC\Auxiliary\Build\vcvars64.bat'
cmd.exe /d /c "call ""$vc"" >nul && set" | ForEach-Object {if ($_ -match '^([^=]+)=(.*)$') {[Environment]::SetEnvironmentVariable($Matches[1],$Matches[2],'Process')}}
$cm = Join-Path $vs 'Common7\IDE\CommonExtensions\Microsoft\CMake'
$env:Path="$cm\CMake\bin;$cm\Ninja;$env:Path"
$env:VULKAN_SDK="$PWD\sdk"
$env:CMAKE_BUILD_PARALLEL_LEVEL=2
cmake.exe -S whisper.cpp-b5907 -B out -G Ninja -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=ON -DGGML_NATIVE=OFF -DGGML_VULKAN=ON -DGGML_BACKEND_DL=OFF -DGGML_OPENMP=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=OFF
if ($LASTEXITCODE) { throw 'configure failed' }
cmake.exe --build out --target whisper --parallel 2 > build.log
if ($LASTEXITCODE) { Get-Content build.log -Tail 20; throw 'build failed' }
[void](New-Item -ItemType Directory -Force $dest)
foreach ($dll in 'ggml-base.dll','ggml-cpu.dll','ggml-vulkan.dll','ggml.dll','whisper.dll') {
    Copy-Item -LiteralPath "out/bin/$dll" -Destination $dest -Force
}
