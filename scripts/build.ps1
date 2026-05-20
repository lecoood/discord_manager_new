param(
    [string]$Output = "bin\collector.exe"
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$env:CGO_ENABLED = "1"

go build -tags mini -o $Output .\cmd\collector
