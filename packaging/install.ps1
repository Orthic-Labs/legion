[CmdletBinding()]
param(
    [string]$Release = "",
    [string]$Archive = "",
    [string]$Sha256 = "",
    [string]$FromSource = "",
    [string]$Root = "",
    [switch]$NoHosts,
    [switch]$NonInteractive,
    [switch]$Help
)

$ErrorActionPreference = "Stop"

$DefaultRelease = "latest"

$usage = @"
usage: install.ps1 [-Release TAG] [options]
       install.ps1 -Archive FILE [-Sha256 HEX] [options]
       install.ps1 -FromSource DIR [options]

With no source it downloads the Windows release archive from GitHub and
checks it against the release's SHA256SUMS.

  -Release TAG       the release to download (default: LEGION_VERSION, else the
                     one this script came with, or the latest).
  -Archive FILE      a Legion release archive (.tar.xz or .zip) for Windows.
                     Its SHA-256 is read from FILE.sha256 unless -Sha256 gives it.
  -FromSource DIR    build the release from a checkout of the repository (needs go).
  -Root DIR          install root (default: %LOCALAPPDATA%\Orthic Labs\Legion).
  -NoHosts           install the files and register no harness.
  -NonInteractive    do not ask before installing.

Environment:
  LEGION_VERSION     pin the release: 1.0.1 or v1.0.1.
  GITHUB_TOKEN       read a release that is not public. It is sent to
                     api.github.com only, never to the host that stores the files.

Installs under your user profile, without administrator rights. The previous
release is kept and is restored if the new one cannot be activated. A harness
asks you to trust the hooks the next time it starts; this script does not
answer for you.
"@

function Fail([string]$Message, [int]$Code = 1) {
    [Console]::Error.WriteLine("install.ps1: $Message")
    exit $Code
}

if ($Help) {
    Write-Output $usage
    exit 0
}
if ($Archive -and $FromSource) {
    Fail "pass -Archive or -FromSource, not both" 2
}
if ($Release -and ($Archive -or $FromSource)) {
    Fail "-Release downloads a release; it does not go with -Archive or -FromSource" 2
}

$work = Join-Path ([System.IO.Path]::GetTempPath()) ("legion-install." + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $work | Out-Null
$code = 0
try {
    if (-not $Archive -and -not $FromSource) {
        if (-not $Release -and $env:LEGION_VERSION) {
            $Release = $env:LEGION_VERSION.Trim()
            if ($Release -ne "latest" -and -not $Release.StartsWith("v")) { $Release = "v$Release" }
        }
        if (-not $Release) { $Release = $env:LEGION_RELEASE }
        if (-not $Release) { $Release = $DefaultRelease }
        if ($Release -match "[\\/?#%\s]") {
            Fail "$Release is not a release tag" 2
        }
        $base = $env:LEGION_RELEASE_BASE
        if (-not $base) { $base = "https://github.com/Orthic-Labs/legion/releases" }
        if ($Release -eq "latest") { $url = "$base/latest/download" } else { $url = "$base/download/$Release" }
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
        $ProgressPreference = "SilentlyContinue"
        $assets = $null
        $api = $env:LEGION_RELEASE_API
        if ($env:GITHUB_TOKEN -and (-not $env:LEGION_RELEASE_BASE -or $api)) {
            if (-not $api) { $api = "https://api.github.com/repos/Orthic-Labs/legion/releases" }
            $api = $api.TrimEnd("/")
            if ($Release -eq "latest") { $listing = "$api/latest" } else { $listing = "$api/tags/$Release" }
            try {
                $found = Invoke-RestMethod -UseBasicParsing -Uri $listing -Headers @{ Authorization = "Bearer $($env:GITHUB_TOKEN)"; Accept = "application/vnd.github+json"; "X-GitHub-Api-Version" = "2022-11-28" }
                $assets = @{}
                foreach ($asset in $found.assets) {
                    if ("$($asset.url)".StartsWith("$api/assets/")) { $assets[$asset.name] = $asset.url }
                }
            }
            catch {
                [Console]::Error.WriteLine("install.ps1: GITHUB_TOKEN did not read the release at $listing; the public address is used.")
                $assets = $null
            }
        }
        $title = "Legion"
        function Save-Shown([string]$Address, [string]$OutFile) {
            $attempt = 1
            while ($true) {
                try {
                    Save-ShownOnce $Address $OutFile
                    return
                }
                catch {
                    if ($attempt -ge 3) { throw }
                    $attempt += 1
                    [Console]::Error.WriteLine("install.ps1: the download of $Address was interrupted; trying again (attempt $attempt of 3)")
                }
            }
        }
        function Save-ShownOnce([string]$Address, [string]$OutFile) {
            $request = [System.Net.HttpWebRequest]::Create($Address)
            $request.UserAgent = "legion-install"
            $response = $request.GetResponse()
            $stream = $null
            $file = $null
            $visible = $true
            $width = 0
            try {
                $total = $response.ContentLength
                $stream = $response.GetResponseStream()
                $file = [System.IO.File]::Create($OutFile)
                $buffer = New-Object byte[] 1048576
                $got = 0
                $clock = [System.Diagnostics.Stopwatch]::StartNew()
                $shown = -1000
                try { $visible = [Console]::CursorVisible; [Console]::CursorVisible = $false } catch { }
                while ($true) {
                    $read = $stream.Read($buffer, 0, $buffer.Length)
                    if ($read -le 0) { break }
                    $file.Write($buffer, 0, $read)
                    $got += $read
                    $spent = $clock.Elapsed.TotalSeconds
                    if ($clock.ElapsedMilliseconds - $shown -lt 1000) { continue }
                    $shown = $clock.ElapsedMilliseconds
                    $line = "Downloading {0}: {1:N1}" -f $title, ($got / 1MB)
                    if ($total -gt 0) { $line += " of {0:N1}" -f ($total / 1MB) }
                    $line += " MB"
                    if ($spent -ge 1) {
                        $rate = $got / $spent
                        $line += ", {0:N1} MB/s" -f ($rate / 1MB)
                        if ($total -gt $got) {
                            $left = [int](($total - $got) / $rate)
                            if ($left -ge 60) { $line += ", about {0} min {1} s left" -f [math]::Floor($left / 60), ($left % 60) } else { $line += ", about $left s left" }
                        }
                    }
                    [Console]::Error.Write("`r" + $line.PadRight($width))
                    $width = $line.Length
                }
                $done = "Downloaded {0}: {1:N1} MB in {2} s" -f $title, ($got / 1MB), [int]$clock.Elapsed.TotalSeconds
                [Console]::Error.WriteLine("`r" + $done.PadRight($width))
                $width = 0
            }
            finally {
                if ($width -gt 0) { [Console]::Error.Write("`r" + "".PadRight($width) + "`r") }
                try { [Console]::CursorVisible = $visible } catch { }
                if ($file) { $file.Dispose() }
                if ($stream) { $stream.Dispose() }
                $response.Close()
            }
        }
        function Get-ReleaseFile([string]$Name, [string]$OutFile, [bool]$Show = $false) {
            if ($null -eq $assets) {
                if ($Show -and -not [Console]::IsErrorRedirected) {
                    Save-Shown "$url/$Name" $OutFile
                    return
                }
                Invoke-WebRequest -UseBasicParsing -Uri "$url/$Name" -OutFile $OutFile
                return
            }
            if (-not $assets.ContainsKey($Name)) { throw "the release has no file named $Name" }
            $request = [System.Net.HttpWebRequest]::Create($assets[$Name])
            $request.AllowAutoRedirect = $false
            $request.UserAgent = "legion-install"
            $request.Accept = "application/octet-stream"
            $request.Headers.Add("Authorization", "Bearer $($env:GITHUB_TOKEN)")
            $request.Headers.Add("X-GitHub-Api-Version", "2022-11-28")
            $response = $request.GetResponse()
            try {
                $status = [int]$response.StatusCode
                if ($status -ge 300 -and $status -lt 400) {
                    $next = $response.Headers["Location"]
                    $response.Close()
                    if ($Show -and -not [Console]::IsErrorRedirected) { Save-Shown $next $OutFile } else { Invoke-WebRequest -UseBasicParsing -Uri $next -OutFile $OutFile }
                    return
                }
                $stream = $response.GetResponseStream()
                $file = [System.IO.File]::Create($OutFile)
                try { $stream.CopyTo($file) } finally { $file.Dispose() }
            }
            finally {
                $response.Close()
            }
        }
        $sums = Join-Path $work "SHA256SUMS"
        try {
            Get-ReleaseFile "SHA256SUMS" $sums
        }
        catch {
            Fail "no Legion release could be read at $url. Pass -Release, -Archive or -FromSource."
        }
        $line = $null
        $tarExe = ""
        if ($env:SystemRoot) { $tarExe = Join-Path $env:SystemRoot "System32\tar.exe" }
        if ($tarExe -and (Test-Path -LiteralPath $tarExe -PathType Leaf)) {
            $tarVersion = (& $tarExe --version 2>$null) -join " "
            if ($tarVersion -match "liblzma") {
                $line = Get-Content -LiteralPath $sums | Where-Object { $_ -match "-windows-x86_64\.tar\.xz$" } | Select-Object -First 1
            }
        }
        if (-not $line) {
            $line = Get-Content -LiteralPath $sums | Where-Object { $_ -match "-windows-x86_64\.zip$" } | Select-Object -First 1
        }
        if (-not $line -and (Get-Content -LiteralPath $sums | Where-Object { $_ -match "-windows-x86_64\.tar\.xz$" })) {
            Fail "this release is published as .tar.xz, and the tar.exe on this machine cannot read xz. Install the latest Windows updates, which bring a tar.exe that can, and run this again."
        }
        if (-not $line) {
            Fail "the release at $url has no archive for windows-x86_64"
        }
        $parts = $line -split "\s+"
        $Sha256 = $parts[0]
        $name = $parts[-1].TrimStart("*")
        if (-not $name -or $name -match "[\\/]") {
            Fail "the release at $url lists an archive name this script will not use: $name"
        }
        $title = "Legion " + ($name -replace "^legion-", "" -replace "-windows-x86_64\.(tar\.xz|zip)$", "")
        Write-Output "install.ps1: downloading $url/$name"
        $Archive = Join-Path $work $name
        try {
            Get-ReleaseFile $name $Archive $true
        }
        catch {
            Fail "$url/$name could not be downloaded"
        }
    }
    if ($Archive) {
        if (-not (Test-Path -LiteralPath $Archive -PathType Leaf)) {
            Fail "$Archive is not a file"
        }
        if (-not $Sha256) {
            $sumFile = "$Archive.sha256"
            if (-not (Test-Path -LiteralPath $sumFile -PathType Leaf)) {
                Fail "no checksum: pass -Sha256 or put $sumFile beside the archive"
            }
            $Sha256 = ((Get-Content -LiteralPath $sumFile -TotalCount 1) -split "\s+")[0]
        }
        $got = (Get-FileHash -LiteralPath $Archive -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($got -ne $Sha256.ToLowerInvariant()) {
            Fail "checksum mismatch for ${Archive}: expected $Sha256, got $got. Nothing was installed."
        }
        $unpacked = Join-Path $work "unpacked"
        if ($Archive.EndsWith(".tar.xz")) {
            New-Item -ItemType Directory -Path $unpacked | Out-Null
            $tarExe = "tar.exe"
            if ($env:SystemRoot) { $tarExe = Join-Path $env:SystemRoot "System32\tar.exe" }
            & $tarExe -xf $Archive -C $unpacked
            if ($LASTEXITCODE -ne 0) {
                Fail "$Archive could not be unpacked; the tar.exe on this machine cannot read .tar.xz. Install the latest Windows updates and run this again."
            }
        }
        else {
            Expand-Archive -LiteralPath $Archive -DestinationPath $unpacked
        }
        $tree = ""
        $candidates = @($unpacked) + @(Get-ChildItem -LiteralPath $unpacked -Directory | ForEach-Object { $_.FullName })
        foreach ($candidate in $candidates) {
            if (Test-Path -LiteralPath (Join-Path $candidate "bin\legion.exe") -PathType Leaf) {
                $tree = $candidate
                break
            }
        }
        if (-not $tree) {
            Fail "$Archive holds no Legion release (no bin\legion.exe)"
        }
    }
    else {
        if (-not (Test-Path -LiteralPath (Join-Path $FromSource "cmd\xtask\main.go") -PathType Leaf)) {
            Fail "$FromSource is not a checkout of the Legion repository"
        }
        if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
            Fail "go is not installed; -FromSource builds the release with it"
        }
        $tree = Join-Path $work "current"
        Write-Output "install.ps1: building the release from $FromSource"
        Push-Location -LiteralPath $FromSource
        try {
            $ErrorActionPreference = "Continue"
            $env:CGO_ENABLED = "0"
            & go run ./cmd/xtask build-binaries *> (Join-Path $work "build.log")
            if ($LASTEXITCODE -ne 0) {
                Get-Content -LiteralPath (Join-Path $work "build.log") -Tail 20 | ForEach-Object { [Console]::Error.WriteLine($_) }
                Fail "the build failed"
            }
            & go run ./cmd/xtask assemble-native-release --out $tree *> (Join-Path $work "assemble.log")
            if ($LASTEXITCODE -ne 0) {
                Get-Content -LiteralPath (Join-Path $work "assemble.log") -Tail 20 | ForEach-Object { [Console]::Error.WriteLine($_) }
                Fail "the release could not be assembled"
            }
        }
        finally {
            $ErrorActionPreference = "Stop"
            Pop-Location
        }
    }

    $legion = Join-Path $tree "bin\legion.exe"
    $arguments = @("update", "--from", $tree)
    if ($Root) { $arguments += @("--root", $Root) }
    if ($NoHosts) { $arguments += "--no-hosts" }

    & $legion @arguments
    if ($LASTEXITCODE -ne 0) {
        Fail "this release cannot be installed here. Nothing was changed."
    }
    if (-not $NonInteractive) {
        $answer = Read-Host "Install this release? [y/N]"
        if ($answer -notin @("y", "Y", "yes", "YES")) {
            Fail "not installed"
        }
    }
    Write-Output "install.ps1: installing; each harness is then registered, which can take a few minutes"
    & $legion @arguments --confirm
    if ($LASTEXITCODE -ne 0) {
        Fail "the install failed; the output above says what was restored"
    }
    Write-Output "install.ps1: installed. Start a new harness session to load it."
}
finally {
    Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
}
exit $code
