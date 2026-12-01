param([string]$CompilerBin, [switch]$RefreshOfficialMedia)
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path $PSScriptRoot -Parent
if (!$CompilerBin) { $CompilerBin = Split-Path (Get-Command gcc -ErrorAction Stop).Source -Parent }
Push-Location $projectRoot
try {
    if ($RefreshOfficialMedia) {
        & python ./scripts/bundle-official-media.py --refresh
        if ($LASTEXITCODE -ne 0) { throw 'Official media refresh failed' }
    }
    & python ./scripts/bundle-official-media.py --check
    if ($LASTEXITCODE -ne 0) { throw 'Bundled official media validation failed' }
    & python ./scripts/build-icon.py --windres (Join-Path $CompilerBin 'windres.exe')
    if ($LASTEXITCODE -ne 0) { throw 'Application icon build failed' }
    & ./scripts/build-opus.ps1 -CompilerBin $CompilerBin
    $oldCGO = $env:CGO_ENABLED
    try {
        $env:CGO_ENABLED = '0'
        & ./scripts/go.ps1 build -trimpath -ldflags '-H=windowsgui' -o build/nightcord-desktop.exe ./cmd/nightcord
        if ($LASTEXITCODE -ne 0) { throw 'Application build failed' }
    } finally { $env:CGO_ENABLED = $oldCGO }
} finally { Pop-Location }
