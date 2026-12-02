# Kiểm tra Go >= 1.26 và Node >= 22 (dùng chung cho các script khác).
function Assert-Version([string]$name, [string]$text, [version]$min) {
  if ($text -notmatch '(\d+)\.(\d+)') { throw "Không đọc được phiên bản $name" }
  $v = [version]"$($Matches[1]).$($Matches[2])"
  if ($v -lt $min) { throw "$name $v quá cũ, cần >= $min" }
}
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw 'Chưa cài Go (winget install --id GoLang.Go -e)' }
if (-not (Get-Command node -ErrorAction SilentlyContinue)) { throw 'Chưa cài Node (winget install --id OpenJS.NodeJS.LTS -e)' }
Assert-Version 'Go' ((go version) -replace '^go version go', '') ([version]'1.26')
Assert-Version 'Node' ((node --version) -replace '^v', '') ([version]'22.0')
