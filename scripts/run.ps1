param(
    [string]$Config = "configs\config.example.json"
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$env:CGO_ENABLED = "1"

go run -tags mini .\cmd\collector --config $Config
