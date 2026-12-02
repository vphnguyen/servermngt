# Build giao diện rồi build binary bin\servermngt.exe (thay cho make build).
# Image Docker để deploy vẫn dùng deploy/Dockerfile.
#   powershell -ExecutionPolicy Bypass -File scripts\build.ps1
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
. "$PSScriptRoot\check.ps1"

Push-Location web
try {
  if (-not (Test-Path node_modules)) { npm ci --no-audit --no-fund }
  npx vite build
  if ($LASTEXITCODE) { exit $LASTEXITCODE }
} finally { Pop-Location }

$env:CGO_ENABLED = '0'
go build -trimpath -o bin\servermngt.exe ./cmd/servermngt
if ($LASTEXITCODE) { exit $LASTEXITCODE }
Write-Host 'Đã build bin\servermngt.exe' -ForegroundColor Green
