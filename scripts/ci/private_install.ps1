[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$Tree,
    [Parameter(Mandatory = $true)][string]$Work
)

$ErrorActionPreference = "Stop"
$here = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$installer = Join-Path $here "packaging\install.ps1"
$site = Join-Path $Work "site"
$root = Join-Path $Work "root\Legion"
$log = Join-Path $Work "out.log"
if (Test-Path -LiteralPath $Work) { Remove-Item -Recurse -Force -LiteralPath $Work }
New-Item -ItemType Directory -Force -Path $Work | Out-Null

$identity = Get-Content -Raw -LiteralPath (Join-Path $Tree "share\legion\release.json") | ConvertFrom-Json
if (-not $identity.sourceRevision) { throw "the build carries no source revision" }
$name = "legion-0.0.0-windows-x86_64.zip"
$archive = Join-Path $Work $name
Compress-Archive -Path (Join-Path $Tree "*") -DestinationPath $archive
$sum = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLower()
$record = @{ schemaVersion = 1; kind = "legion-release-archives"; releaseVersion = $identity.releaseVersion; sourceRevision = $identity.sourceRevision; archives = @(@{ file = $name; goos = "windows"; goarch = "amd64"; sha256 = $sum }) }
foreach ($tag in "latest", "v0.0.0-private") {
    $folder = Join-Path $site "files\$tag"
    New-Item -ItemType Directory -Force -Path $folder | Out-Null
    Copy-Item -LiteralPath $archive -Destination (Join-Path $folder $name)
    Set-Content -Encoding ascii -LiteralPath (Join-Path $folder "SHA256SUMS") -Value "$sum  $name"
    Set-Content -Encoding ascii -LiteralPath (Join-Path $folder "release-archives.json") -Value ($record | ConvertTo-Json -Depth 4)
}

function Set-Variables([string]$Token, [string]$Version) {
    if ($Token) { $env:GITHUB_TOKEN = $Token } else { Remove-Item Env:GITHUB_TOKEN -ErrorAction SilentlyContinue }
    if ($Version) { $env:LEGION_VERSION = $Version } else { Remove-Item Env:LEGION_VERSION -ErrorAction SilentlyContinue }
}

function Invoke-Installer([string]$Shell, [string]$Token, [string]$Version) {
    if (Test-Path -LiteralPath (Split-Path -Parent $root)) { Remove-Item -Recurse -Force -LiteralPath (Split-Path -Parent $root) }
    Set-Variables $Token $Version
    $ErrorActionPreference = "Continue"
    & $Shell -NoProfile -ExecutionPolicy Bypass -File $installer -Root $root -NoHosts -NonInteractive *> $log
    $code = $LASTEXITCODE
    $ErrorActionPreference = "Stop"
    return $code
}

function Assert-Installed([string]$What) {
    & (Join-Path $root "current\bin\legion.exe") hook identity | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "$What has no working hook program" }
}

function Stop-With([string]$Message) {
    if (Test-Path -LiteralPath $log) { Get-Content -LiteralPath $log | Write-Output }
    throw $Message
}

$python = (Get-Command python -ErrorAction Stop).Source
$server = Start-Process -FilePath $python -ArgumentList "-I", "`"$(Join-Path $here 'scripts\ci\private_release_server.py')`"", "`"$site`"", "secret" -PassThru -WindowStyle Hidden
try {
    $portFile = Join-Path $site "port"
    foreach ($try in 1..60) {
        if ((Test-Path -LiteralPath $portFile) -and (Get-Content -Raw -LiteralPath $portFile)) { break }
        Start-Sleep -Milliseconds 500
    }
    if (-not (Test-Path -LiteralPath $portFile)) { throw "the stand-in server did not start" }
    $port = (Get-Content -Raw -LiteralPath $portFile).Trim()
    $env:LEGION_RELEASE_BASE = "http://127.0.0.1:1/not-public"
    $env:LEGION_RELEASE_API = "http://127.0.0.1:$port"
    Remove-Item Env:LEGION_RELEASE -ErrorAction SilentlyContinue

    foreach ($shell in "powershell", "pwsh") {
        if ((Invoke-Installer $shell "" "") -eq 0) { Stop-With "$shell installed a release that is not public without a token" }
        if (Test-Path -LiteralPath $root) { Stop-With "$shell left files behind after a refused install" }
        if ((Invoke-Installer $shell "wrong" "") -eq 0) { Stop-With "$shell installed the release with a token that is refused" }
        if (-not (Select-String -Quiet -SimpleMatch -LiteralPath $log -Pattern "GITHUB_TOKEN did not read the release")) { Stop-With "$shell did not report the refused token" }
        if ((Invoke-Installer $shell "secret" "") -ne 0) { Stop-With "$shell did not install the newest release with the token" }
        Assert-Installed "the release $shell installed with the token"
        if ((Invoke-Installer $shell "secret" "0.0.0-private") -ne 0) { Stop-With "$shell did not honour LEGION_VERSION" }
        Assert-Installed "the pinned release $shell installed"
        if ((Invoke-Installer $shell "secret" "v0.0.0-private") -ne 0) { Stop-With "$shell did not honour LEGION_VERSION with its v" }
        if ((Invoke-Installer $shell "secret" "9.9.9") -eq 0) { Stop-With "$shell installed a version that is not published" }
        if (Test-Path -LiteralPath (Join-Path $site "leaked")) { Stop-With "$shell sent the token to the host that stores the files" }
    }

    if ((Invoke-Installer "pwsh" "secret" "0.0.0-private") -ne 0) { Stop-With "the release for legion update did not install" }
    $installed = Join-Path $root "current\bin\legion.exe"
    Set-Variables "secret" "0.0.0-private"
    $answer = & $installed update --root $root --no-hosts --no-path --confirm | ConvertFrom-Json
    if ($LASTEXITCODE -ne 0 -or $answer.status -ne "current") { throw "legion update with the token should find the installed release current, got $($answer.status)" }
    if (-not ($answer.steps | Where-Object { $_.name -eq "sign-in" -and $_.status -eq "ok" })) { throw "legion update did not read the release with the token" }
    Set-Variables "" "0.0.0-private"
    $ErrorActionPreference = "Continue"
    & $installed update --root $root --no-hosts --no-path --confirm *> $log
    $code = $LASTEXITCODE
    $ErrorActionPreference = "Stop"
    if ($code -eq 0) { Stop-With "legion update read a release that is not public without a token" }
    if (Test-Path -LiteralPath (Join-Path $site "leaked")) { throw "legion update sent the token to the host that stores the files" }
}
finally {
    Stop-Process -Id $server.Id -Force -ErrorAction SilentlyContinue
    Remove-Item Env:LEGION_RELEASE_BASE, Env:LEGION_RELEASE_API, Env:GITHUB_TOKEN, Env:LEGION_VERSION -ErrorAction SilentlyContinue
}
Write-Output "private_install.ps1: a private release installs with GITHUB_TOKEN under Windows PowerShell and PowerShell 7, LEGION_VERSION pins it, legion update reads it, and the token stays on the API host"
exit 0
