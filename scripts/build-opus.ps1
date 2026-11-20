param([string]$CompilerBin)
$ErrorActionPreference = 'Stop'
if (!$CompilerBin) { $CompilerBin = Split-Path (Get-Command gcc -ErrorAction Stop).Source -Parent }
$projectRoot = Split-Path $PSScriptRoot -Parent
$opusSource = Join-Path $projectRoot '.tools/opus-src'
$opusBuild = Join-Path $projectRoot '.tools/opus-build'
$revision = 'ddbe48383984d56acd9e1ab6a090c54ca6b735a6'
if (!(Test-Path -LiteralPath $opusSource)) {
    & git clone --depth 1 --branch v1.5.2 https://github.com/xiph/opus.git $opusSource
    if ($LASTEXITCODE -ne 0) { throw 'Cannot download Opus source' }
}
$actual = & git -C $opusSource rev-parse HEAD
if ($actual.Trim() -ne $revision) { throw "Unexpected Opus revision: $actual" }
$sourceChanges = & git -C $opusSource status --porcelain --untracked-files=no
if ($sourceChanges) { throw 'Opus checkout has changes; review before packaging' }
$previousPath = $env:PATH
try {
    $env:PATH = "$CompilerBin;$previousPath"
    & cmake -S $opusSource -B $opusBuild -G Ninja -DCMAKE_BUILD_TYPE=Release -DOPUS_BUILD_SHARED_LIBRARY=ON -DOPUS_BUILD_TESTING=OFF -DOPUS_BUILD_PROGRAMS=OFF -DOPUS_INSTALL_PKG_CONFIG_MODULE=OFF -DOPUS_INSTALL_CMAKE_CONFIG_MODULE=OFF -DCMAKE_SHARED_LINKER_FLAGS=-static '-DCMAKE_C_STANDARD_LIBRARIES=-lkernel32 -luser32 -lgdi32 -lwinspool -lshell32 -lole32 -loleaut32 -luuid -lcomdlg32 -ladvapi32'
    if ($LASTEXITCODE -ne 0) { throw 'Opus configuration failed' }
    & cmake --build $opusBuild --parallel 4
    if ($LASTEXITCODE -ne 0) { throw 'Opus build failed' }
    $imports = & objdump -p (Join-Path $opusBuild 'libopus.dll')
    if ($LASTEXITCODE -ne 0) { throw 'Cannot inspect DLL dependencies' }
    if ($imports -match 'DLL Name:.*(libssp|libgcc|libwinpthread)') { throw 'Unexpected compiler runtime DLL dependency' }
    New-Item -ItemType Directory -Path (Join-Path $projectRoot 'build') -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $opusBuild 'libopus.dll') -Destination (Join-Path $projectRoot 'build/opus.dll')
    $compiler = (& gcc --version | Select-Object -First 1)
    @{ opus = '1.5.2'; opusRevision = $revision; compiler = $compiler; staticCompilerRuntime = $true } |
        ConvertTo-Json | Set-Content -Encoding utf8 (Join-Path $projectRoot 'build/opus-build.json')
} finally { $env:PATH = $previousPath }
