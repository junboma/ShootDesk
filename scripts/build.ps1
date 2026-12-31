param([switch]$Signed,[string]$KeyPath,[string]$CertPath)
. "$PSScriptRoot/common.ps1"
if ($Signed) {
    if (-not $KeyPath) { $KeyPath=Join-Path $StudioRoot '.local/signing/developer.key' }
    if (-not $CertPath) { $CertPath=Join-Path $StudioRoot '.local/signing/developer.crt' }
    $KeyPath=(Resolve-Path -LiteralPath $KeyPath -ErrorAction Stop).Path
    $CertPath=(Resolve-Path -LiteralPath $CertPath -ErrorAction Stop).Path
    $StudioSourcePrefix=[IO.Path]::GetFullPath((Join-Path $StudioRoot 'package'))+[IO.Path]::DirectorySeparatorChar
    if ($KeyPath.StartsWith($StudioSourcePrefix,[StringComparison]::OrdinalIgnoreCase)) { throw '私钥不能放在应用打包目录内。' }
}
$StudioPackage = Join-Path $StudioRoot 'package'
$StudioDist = Join-Path $StudioRoot 'dist'
$StudioBinDir = Join-Path $StudioPackage 'app/bin'
New-Item -ItemType Directory -Path $StudioBinDir -Force | Out-Null
New-Item -ItemType Directory -Path $StudioDist -Force | Out-Null
$StudioOldEnv = @{ CGO_ENABLED=$env:CGO_ENABLED; GOOS=$env:GOOS; GOARCH=$env:GOARCH; GOAMD64=$env:GOAMD64 }
try {
    $env:CGO_ENABLED='0'; $env:GOOS='linux'; $env:GOARCH='amd64'; $env:GOAMD64='v1'
    Invoke-StudioGo -GoArguments @('build','-trimpath','-ldflags','-s -w','-o',(Join-Path $StudioBinDir 'lumotionflow'),'.')
} finally {
    foreach ($StudioKey in $StudioOldEnv.Keys) { Set-Item -Path "Env:$StudioKey" -Value $StudioOldEnv[$StudioKey] }
}
# Notices enumerate the full module graph, including modules not extracted by compilation.
Invoke-StudioGo -GoArguments @('mod','download','all')
Invoke-StudioGo -GoArguments @('run','./cmd/packtool','--notices',(Join-Path $StudioPackage 'app/THIRD_PARTY_NOTICES.txt'))
# Only retired generated package inputs are removed; application data is elsewhere.
foreach ($StudioRetiredInput in @('app/bin/shootdesk','app/bin/feishu-probe','app/FEISHU_THIRD_PARTY_NOTICES.txt')) {
    $StudioRetiredPath=Join-Path $StudioPackage $StudioRetiredInput
    if (Test-Path -LiteralPath $StudioRetiredPath) { Remove-Item -LiteralPath $StudioRetiredPath -Force }
}
$StudioUtf8 = [Text.UTF8Encoding]::new($false)
$StudioShellScripts = @((Get-ChildItem -LiteralPath (Join-Path $StudioPackage 'cmd') -File)) + @((Get-ChildItem -LiteralPath (Join-Path $StudioPackage 'app') -Filter '*.sh' -File -Recurse))
foreach ($StudioScript in $StudioShellScripts) {
    [IO.File]::WriteAllText($StudioScript.FullName, [IO.File]::ReadAllText($StudioScript.FullName).Replace("`r`n", "`n"), $StudioUtf8)
}
$StudioFnpack = if ($env:FNPACK) { $env:FNPACK } else { Join-Path $StudioRoot '.tools/fnpack.exe' }
if (-not (Test-Path -LiteralPath $StudioFnpack)) { throw '未找到 fnpack，请设置 FNPACK。' }
$StudioPackArguments = @('build')
if (-not $Signed) { $StudioPackArguments += '--nosign' }
else { $StudioPackArguments += @('--key',$KeyPath,'--cert',$CertPath) }
$StudioPackArguments += @('--directory', $StudioPackage)
Push-Location $StudioDist
try {
    & $StudioFnpack @StudioPackArguments
    if ($LASTEXITCODE -ne 0) { throw '飞牛安装包构建失败。' }
} finally { Pop-Location }

if (-not $Signed) { Invoke-StudioGo -GoArguments @('run','./cmd/packtool','--fix',(Join-Path $StudioDist 'lumotionflow.fpk')) }

$StudioVerifyArguments = @((Join-Path $StudioRoot 'scripts/verify-package.py'), (Join-Path $StudioDist 'lumotionflow.fpk'))
if ($Signed) { $StudioVerifyArguments += @('--signed','--cert',$CertPath) }
else { $StudioVerifyArguments += '--strict-posix' }
& python @StudioVerifyArguments
if ($LASTEXITCODE -ne 0) { throw 'FPK 归档检查失败，不得交付此安装包。' }
