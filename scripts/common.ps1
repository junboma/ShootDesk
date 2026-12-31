$ErrorActionPreference = 'Stop'
$StudioRoot = Split-Path -Parent $PSScriptRoot
$StudioGo = Join-Path $StudioRoot '.tools/go-sdk/go/bin/go.exe'
if (-not (Test-Path -LiteralPath $StudioGo)) {
    $StudioGo = (Get-Command go -ErrorAction Stop).Source
}
$StudioBackend = Join-Path $StudioRoot 'backend'
function Invoke-StudioGo {
    param([Parameter(ValueFromRemainingArguments = $true)][string[]]$GoArguments)
    Push-Location $StudioBackend
    try {
        & $StudioGo @GoArguments
        if ($LASTEXITCODE -ne 0) { throw "Go 命令失败，退出码 $LASTEXITCODE" }
    } finally { Pop-Location }
}
