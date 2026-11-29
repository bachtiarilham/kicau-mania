#Requires -Version 7.0
[CmdletBinding()]param()
$ErrorActionPreference='Stop'
$appRoot=[IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
Push-Location $appRoot
try {
    & go build -o 'bin/local-server.exe' ./cmd/api
    if ($LASTEXITCODE -ne 0) { throw 'Build failed: local-server' }
    & go build -o 'runtime/tools/lan-config.exe' ./cmd/lan-config
    if ($LASTEXITCODE -ne 0) { throw 'Build failed: lan-config' }
    Write-Host 'Binaries prepared. Startup will not compile or download dependencies.'
} finally { Pop-Location }
