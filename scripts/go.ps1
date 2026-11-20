$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path $PSScriptRoot -Parent
$localGo = Join-Path $projectRoot '.tools/go'
if (Test-Path (Join-Path $localGo 'bin/go.exe')) {
    $env:GOROOT = $localGo
    $env:GOPATH = Join-Path $projectRoot '.tools/gopath'
    $env:PATH = "$localGo/bin;$env:PATH"
}
Push-Location $projectRoot
try { & go @args; exit $LASTEXITCODE } finally { Pop-Location }
