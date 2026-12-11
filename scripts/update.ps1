# Update ctx from the latest or a pinned stable Windows GitHub Release.
$ErrorActionPreference = 'Stop'
$repo = 'Bedatty-Engineering/context-manger'
$requestedVersion = if ($env:CTX_VERSION) { $env:CTX_VERSION } else { 'latest' }
if ($requestedVersion -ne 'latest' -and $requestedVersion -notmatch '^v\d+\.\d+\.\d+$') {
    throw 'CTX_VERSION must be latest or a stable tag such as v1.2.3.'
}

$installedCommand = Get-Command ctx.exe -ErrorAction SilentlyContinue
$installDir = if ($env:CTX_INSTALL_DIR) {
    $env:CTX_INSTALL_DIR
} elseif ($installedCommand) {
    Split-Path $installedCommand.Source
} else {
    throw 'ctx.exe was not found on PATH; set CTX_INSTALL_DIR to its directory.'
}
$target = Join-Path $installDir 'ctx.exe'
if (-not (Test-Path $target)) { throw "ctx is not installed at $target." }

$architecture = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
$arch = switch ($architecture.ToUpperInvariant()) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { throw "Unsupported Windows architecture: $architecture" }
}
$releaseTag = if ($requestedVersion -eq 'latest') {
    (Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest").tag_name
} else {
    $requestedVersion
}
$releaseVersion = $releaseTag.TrimStart('v')
$asset = "ctx_${releaseVersion}_windows_$arch.zip"
$base = "https://github.com/$repo/releases/download/$releaseTag"
$temp = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $temp | Out-Null
try {
    $archive = Join-Path $temp $asset
    Invoke-WebRequest -Uri "$base/$asset" -OutFile $archive
    Invoke-WebRequest -Uri "$base/checksums.txt" -OutFile (Join-Path $temp 'checksums.txt')
    $line = Get-Content (Join-Path $temp 'checksums.txt') | Where-Object { $_ -match "\s+$([regex]::Escape($asset))$" } | Select-Object -First 1
    if (-not $line) { throw "Checksum for $asset is missing." }
    $expected = ($line -split '\s+')[0].ToLowerInvariant()
    $actual = (Get-FileHash $archive -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actual -ne $expected) { throw "Checksum verification failed for $asset." }

    $package = Join-Path $temp 'package'
    Expand-Archive -Path $archive -DestinationPath $package
    $newBinary = Join-Path $package 'ctx.exe'
    if (-not (Test-Path $newBinary)) { throw 'Release archive does not contain ctx.exe.' }
    $temporaryBinary = Join-Path $installDir '.ctx-update.exe'
    Copy-Item $newBinary $temporaryBinary -Force
    Move-Item $temporaryBinary $target -Force
    Write-Host "Updated ctx to $releaseTag in $installDir"
} finally {
    Remove-Item $temp -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item (Join-Path $installDir '.ctx-update.exe') -Force -ErrorAction SilentlyContinue
}
