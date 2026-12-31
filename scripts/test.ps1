. "$PSScriptRoot/common.ps1"
Invoke-StudioGo test -count=1 ./...
Invoke-StudioGo vet ./...
if (Get-Command node -ErrorAction SilentlyContinue) {
    foreach ($StudioJS in (Get-ChildItem -LiteralPath (Join-Path $StudioRoot 'package/app/www') -Filter '*.js' -File)) {
        & node --check $StudioJS.FullName
        if ($LASTEXITCODE -ne 0) { throw "前端语法检查失败：$StudioJS" }
    }
    $StudioTestFiles = @(Get-ChildItem -LiteralPath (Join-Path $StudioRoot 'tests') -Filter '*.test.mjs' -File | ForEach-Object { $_.FullName })
    & node --test @StudioTestFiles
    if ($LASTEXITCODE -ne 0) { throw '表单与冲突处理测试失败' }
}
