# Chạy môi trường phát triển trên máy (không qua Docker):
#   backend Go  :8080  (go run, đọc DB thật data/servermngt.db)
#   Vite        :5173  (sửa giao diện tự cập nhật, proxy /api → :8080)
# Mở http://localhost:5173. Ctrl+C để dừng cả hai.
#
#   powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 [-Db data\khac.db] [-Port 8080]
param(
  [string]$Db = 'data\servermngt.db',
  [int]$Port = 8080
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
. "$PSScriptRoot\check.ps1"

if (-not (Test-Path 'web\node_modules')) {
  Push-Location web; npm ci --no-audit --no-fund; Pop-Location
}

$env:API_URL = "http://localhost:$Port"
$vite = Start-Process -FilePath 'cmd.exe' -ArgumentList '/c', 'npm run dev' -WorkingDirectory "$root\web" -NoNewWindow -PassThru
Write-Host "Vite: http://localhost:5173  (backend :$Port, DB $Db)" -ForegroundColor Cyan
try {
  go run ./cmd/servermngt -db $Db -addr ":$Port"
} finally {
  # Dừng Vite (cmd.exe và các tiến trình con).
  & taskkill /PID $vite.Id /T /F *> $null
}
