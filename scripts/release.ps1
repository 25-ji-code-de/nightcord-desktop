param([string]$CompilerBin, [switch]$RefreshOfficialMedia, [switch]$Lite)
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path $PSScriptRoot -Parent
Push-Location $projectRoot
try {
    & ./scripts/build.ps1 -CompilerBin $CompilerBin -RefreshOfficialMedia:$RefreshOfficialMedia -Lite:$Lite
    $variantArgs = @()
    $packageArgs = @()
    if ($Lite) { $variantArgs = @('-tags=lite'); $packageArgs = @('--lite') }
    & ./scripts/go.ps1 test @variantArgs ./... -timeout=35m -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Tests failed' }
    New-Item -ItemType Directory -Path .qa -Force | Out-Null
    & ./scripts/go.ps1 mod download
    if ($LASTEXITCODE -ne 0) { throw 'Cannot download dependency notices' }
    $modules = & ./scripts/go.ps1 list -m -json all
    if ($LASTEXITCODE -ne 0) { throw 'Cannot resolve dependency notices' }
    [IO.File]::WriteAllText((Join-Path $projectRoot '.qa/modules.json'), ($modules -join "`n"), [Text.UTF8Encoding]::new($false))
    $goVersion = & ./scripts/go.ps1 env GOVERSION
    if ($LASTEXITCODE -ne 0) { throw 'Cannot read Go version' }
    [IO.File]::WriteAllText((Join-Path $projectRoot '.qa/go-version.txt'), $goVersion.Trim(), [Text.UTF8Encoding]::new($false))
    & python ./scripts/check-source.py
    if ($LASTEXITCODE -ne 0) { throw 'Source tree check failed' }
    & python ./scripts/package.py @packageArgs
    if ($LASTEXITCODE -ne 0) { throw 'Packaging failed' }
    & python ./scripts/smoke-package.py @packageArgs
    if ($LASTEXITCODE -ne 0) { throw 'Standalone package verification failed' }
} finally { Pop-Location }
