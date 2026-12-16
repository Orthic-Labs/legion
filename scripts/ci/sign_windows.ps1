param(
    [string]$Bin,
    [string]$Manifest,
    [switch]$SelfSigned
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

if ([bool]$Bin -eq [bool]$Manifest) { throw 'usage: sign_windows.ps1 -Bin DIR [-SelfSigned] | sign_windows.ps1 -Manifest FILE [-SelfSigned]' }
$temp = $env:RUNNER_TEMP
if (-not $temp) { $temp = [System.IO.Path]::GetTempPath() }
$tools = Join-Path $temp 'artifact-signing-tools'
if (Test-Path -LiteralPath $tools) { Remove-Item -Recurse -Force -LiteralPath $tools }
New-Item -ItemType Directory -Force -Path $tools | Out-Null
$packages = @(
    @{ Name = 'client'; Url = 'https://api.nuget.org/v3-flatcontainer/microsoft.artifactsigning.client/1.0.128/microsoft.artifactsigning.client.1.0.128.nupkg'; Hash = '74BD7D27E6CE1051409C38D9B46BC8DF0400ECD643D51FFBF2AC00869061E40B' },
    @{ Name = 'sdk'; Url = 'https://api.nuget.org/v3-flatcontainer/microsoft.windows.sdk.buildtools/10.0.26100.4188/microsoft.windows.sdk.buildtools.10.0.26100.4188.nupkg'; Hash = '180DEB372659029864C10A0C04787833234D64AACD1D2C0661D2C00295D8E022' }
)
foreach ($package in $packages) {
    $zip = Join-Path $tools "$($package.Name).zip"
    Invoke-WebRequest -UseBasicParsing -Uri $package.Url -OutFile $zip
    if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $package.Hash) {
        throw "$($package.Name): the download does not have the pinned SHA-256"
    }
    Expand-Archive -LiteralPath $zip -DestinationPath (Join-Path $tools $package.Name)
}
$dlib = Join-Path $tools 'client\bin\x64\Azure.CodeSigning.Dlib.dll'
$signtool = Join-Path $tools 'sdk\bin\10.0.26100.0\x64\signtool.exe'
foreach ($path in $dlib, $signtool) {
    if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { throw "$path is not in the pinned package" }
}

$what = 'programs'
if ($Manifest) {
    $what = 'catalog of the release manifest'
    $Manifest = (Resolve-Path -LiteralPath $Manifest).Path
    if ($Manifest -notmatch '\.json$') { throw "$Manifest is not a release manifest (.json)" }
    $catalog = $Manifest -replace '\.json$', '.cat'
    if (Test-Path -LiteralPath $catalog) { Remove-Item -Force -LiteralPath $catalog }
    New-FileCatalog -Path $Manifest -CatalogFilePath $catalog -CatalogVersion 2.0 | Out-Null
    if ((Test-FileCatalog -Path $Manifest -CatalogFilePath $catalog) -ne 'Valid') { throw "$catalog does not hold the hash of $Manifest" }
    $files = @($catalog)
}
else {
    $files = @(Get-ChildItem -LiteralPath $Bin -Filter *.exe | ForEach-Object { $_.FullName })
    if ($files.Count -eq 0) { throw "no programs to sign in $Bin" }
}

if ($SelfSigned) {
    $certificate = New-SelfSignedCertificate -Type CodeSigningCert -Subject 'CN=Legion signing rehearsal' -CertStoreLocation 'Cert:\CurrentUser\My' -NotAfter (Get-Date).AddDays(1)
    try {
        & $signtool sign /v /fd SHA256 /sha1 $certificate.Thumbprint @files
        if ($LASTEXITCODE -ne 0) { throw 'the rehearsal signing failed' }
        foreach ($file in $files) {
            $signature = Get-AuthenticodeSignature -LiteralPath $file
            if (-not $signature.SignerCertificate -or $signature.SignerCertificate.Thumbprint -ne $certificate.Thumbprint) {
                throw "$file does not carry the rehearsal signature"
            }
            if ($signature.Status -eq 'HashMismatch' -or $signature.Status -eq 'NotSigned') {
                throw "$file has signature status $($signature.Status)"
            }
        }
    }
    finally {
        Remove-Item -LiteralPath "Cert:\CurrentUser\My\$($certificate.Thumbprint)" -Force -ErrorAction SilentlyContinue
    }
    if ($Manifest -and (Test-FileCatalog -Path $Manifest -CatalogFilePath $catalog) -ne 'Valid') { throw "the signed catalog no longer holds the hash of $Manifest" }
    Write-Output "sign_windows.ps1: rehearsal: signed $($files.Count) $what with a throwaway certificate; this is not a release signature"
    return
}

foreach ($name in 'AZURE_ARTIFACT_SIGNING_ENDPOINT', 'AZURE_ARTIFACT_SIGNING_ACCOUNT', 'AZURE_ARTIFACT_SIGNING_PROFILE') {
    if (-not (Get-Item "Env:$name" -ErrorAction SilentlyContinue).Value) { throw "$name is not set in the release environment" }
}
$metadata = Join-Path $tools 'signing-metadata.json'
@{ Endpoint = $env:AZURE_ARTIFACT_SIGNING_ENDPOINT; CodeSigningAccountName = $env:AZURE_ARTIFACT_SIGNING_ACCOUNT; CertificateProfileName = $env:AZURE_ARTIFACT_SIGNING_PROFILE } | ConvertTo-Json | Set-Content -LiteralPath $metadata -Encoding ascii
& $signtool sign /v /fd SHA256 /tr 'http://timestamp.acs.microsoft.com' /td SHA256 /dlib $dlib /dmdf $metadata @files
if ($LASTEXITCODE -ne 0) { throw 'signing failed' }
& $signtool verify /pa @files
if ($LASTEXITCODE -ne 0) { throw 'a signature did not verify' }
if ($Manifest -and (Test-FileCatalog -Path $Manifest -CatalogFilePath $catalog) -ne 'Valid') { throw "the signed catalog no longer holds the hash of $Manifest" }
Write-Output "sign_windows.ps1: signed $($files.Count) $what"
