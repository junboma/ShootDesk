param([string]$UserName = 'admin', [int]$Port = 39270)
. "$PSScriptRoot/common.ps1"
if ($env:DEV_USER) { $UserName = $env:DEV_USER }
if ($env:PORT) { $Port = [int]$env:PORT }
$StudioBinDir = Join-Path $StudioRoot '.local/bin'
New-Item -ItemType Directory -Path $StudioBinDir -Force | Out-Null
$StudioExe = Join-Path $StudioBinDir 'lumotionflow.exe'
$PreviousCGO = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = '0'
    Invoke-StudioGo -GoArguments @('build','-trimpath','-o',$StudioExe,'.')
} finally { $env:CGO_ENABLED = $PreviousCGO }
& $StudioExe --dev --dev-user $UserName --port $Port --data (Join-Path $StudioRoot '.local/lumotionflow-data') --www (Join-Path $StudioRoot 'package/app/www')
exit $LASTEXITCODE
