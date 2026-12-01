param([string]$CompilerBin, [switch]$RefreshOfficialMedia, [switch]$Lite)
$ErrorActionPreference = 'Stop'
if ($Lite -and $RefreshOfficialMedia) { throw 'Lite does not use bundled media; omit -RefreshOfficialMedia' }
$projectRoot = Split-Path $PSScriptRoot -Parent
if (!$CompilerBin) { $CompilerBin = Split-Path (Get-Command gcc -ErrorAction Stop).Source -Parent }
Push-Location $projectRoot
try {
    if (!$Lite) {
        if ($RefreshOfficialMedia) {
            & python ./scripts/bundle-official-media.py --refresh
            if ($LASTEXITCODE -ne 0) { throw 'Official media refresh failed' }
        }
        & python ./scripts/bundle-official-media.py --check
        if ($LASTEXITCODE -ne 0) { throw 'Bundled official media validation failed' }
    }
    $variantArgs = @()
    $output = 'build/nightcord-desktop.exe'
    if ($Lite) { $variantArgs = @('-tags=lite'); $output = 'build/nightcord-desktop-lite.exe' }
    & python ./scripts/build-icon.py --windres (Join-Path $CompilerBin 'windres.exe')
    if ($LASTEXITCODE -ne 0) { throw 'Application icon build failed' }
    & ./scripts/build-opus.ps1 -CompilerBin $CompilerBin
    $oldCGO = $env:CGO_ENABLED
    try {
        $env:CGO_ENABLED = '0'
        & ./scripts/go.ps1 build @variantArgs -trimpath -ldflags '-H=windowsgui' -o $output ./cmd/nightcord
        if ($LASTEXITCODE -ne 0) { throw 'Application build failed' }
    } finally { $env:CGO_ENABLED = $oldCGO }
} finally { Pop-Location }
