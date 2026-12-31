param([switch]$Connect, [switch]$SendTest, [string]$Timeout='5m')
. "$PSScriptRoot/common.ps1"
$StudioProbeArguments = @('run','.')
if ($Connect) { $StudioProbeArguments += '--connect' }
if ($SendTest) { $StudioProbeArguments += '--send-test' }
$StudioProbeArguments += @('--timeout', $Timeout)
Push-Location (Join-Path $StudioRoot 'tools/feishu-probe')
try {
    & $StudioGo @StudioProbeArguments
    if ($LASTEXITCODE -ne 0) { throw '飞书接入测试未通过，请按上述提示核对。' }
} finally { Pop-Location }
