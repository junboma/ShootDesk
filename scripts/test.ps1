. "$PSScriptRoot/common.ps1"
Invoke-StudioGo test -count=1 ./...
Invoke-StudioGo vet ./...
Push-Location (Join-Path $StudioRoot 'tools/feishu-probe')
try {
    & $StudioGo test -count=1 ./...
    if ($LASTEXITCODE -ne 0) { throw '飞书 M0 离线测试失败' }
    & $StudioGo vet ./...
    if ($LASTEXITCODE -ne 0) { throw '飞书 M0 静态检查失败' }
} finally { Pop-Location }
if (Get-Command node -ErrorAction SilentlyContinue) {
    foreach ($StudioJS in (Get-ChildItem -LiteralPath (Join-Path $StudioRoot 'package/app/www') -Filter '*.js' -File)) {
        & node --check $StudioJS.FullName
        if ($LASTEXITCODE -ne 0) { throw "前端语法检查失败：$StudioJS" }
    }
    $StudioTestFiles = @(Get-ChildItem -LiteralPath (Join-Path $StudioRoot 'tests') -Filter '*.test.mjs' -File | ForEach-Object { $_.FullName })
    & node --test @StudioTestFiles
    if ($LASTEXITCODE -ne 0) { throw '表单与冲突处理测试失败' }
}
