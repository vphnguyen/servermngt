# Chạy test Go + test web trên máy (thay cho make test / make docker-test).
#   powershell -ExecutionPolicy Bypass -File scripts\test.ps1
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
. "$PSScriptRoot\check.ps1"

go vet ./...
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go test ./...
if ($LASTEXITCODE) { exit $LASTEXITCODE }
Push-Location web
try {
  if (-not (Test-Path node_modules)) { npm ci --no-audit --no-fund }
  npx vitest run
  if ($LASTEXITCODE) { exit $LASTEXITCODE }
} finally { Pop-Location }
