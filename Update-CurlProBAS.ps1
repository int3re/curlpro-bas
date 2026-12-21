#requires -Version 5.1
[CmdletBinding(DefaultParameterSetName='GitHub')]
param(
    [string]$BasPath,
    [Parameter(ParameterSetName='Local', Mandatory)][string]$ArchivePath,
    [Parameter(ParameterSetName='Local', Mandatory)][ValidatePattern('^[0-9a-fA-F]{64}$')][string]$SHA256,
    [switch]$CheckOnly,
    [switch]$Reinstall
)
$ErrorActionPreference = 'Stop'
if (-not $BasPath) {
    $apps = Join-Path $env:APPDATA 'BrowserAutomationStudio\apps'
    $BasPath = Get-ChildItem -LiteralPath $apps -Directory |
        Where-Object { $_.Name -match '^\d+(\.\d+){1,3}$' -and
                       (Test-Path -LiteralPath (Join-Path $_.FullName 'BrowserAutomationStudio.exe') -PathType Leaf) } |
        Sort-Object { [version]$_.Name } -Descending | Select-Object -First 1 -ExpandProperty FullName
}
if (-not $BasPath) { throw 'BAS installation not found. Use -BasPath.' }
$BasPath = (Get-Item -LiteralPath $BasPath).FullName
$exe = Join-Path $BasPath 'BrowserAutomationStudio.exe'
if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) { throw "Missing $exe" }
$custom = Join-Path $BasPath 'custom'
$dest = Join-Path $custom 'CurlPro'
function Get-CurlProModuleVersion([string]$Path) {
    $meta = Get-Content -LiteralPath (Join-Path $Path 'manifest.json') -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($meta.name -cne 'CurlPro' -or $meta.developer_name -cne 'int3re' -or
        $meta.major_version -notmatch '^\d+$' -or $meta.minor_version -notmatch '^\d+$') {
        throw 'Unexpected module identity or version.'
    }
    return [version]"$($meta.major_version).$($meta.minor_version)"
}
$current = [version]'0.0'
if (Test-Path -LiteralPath $dest) { $current = Get-CurlProModuleVersion $dest }
$latest = $null
if ($PSCmdlet.ParameterSetName -eq 'GitHub') {
    $release = Invoke-RestMethod 'https://api.github.com/repos/int3re/curlpro-bas/releases/latest'
    if ($release.tag_name -notmatch '^v(\d+\.\d+)\.0$') { throw 'Unexpected release tag.' }
    $latest = [version]$Matches[1]
    if ($CheckOnly -or $latest -lt $current -or ($latest -eq $current -and -not $Reinstall)) {
        Write-Output "CurlPro BAS installed $current, latest $latest"
        return
    }
    $assetName = "CurlPro-BAS-$latest.zip"
    $asset = @($release.assets | Where-Object { $_.name -ceq $assetName })
    if ($asset.Count -ne 1 -or $asset[0].digest -notmatch '^sha256:([a-fA-F0-9]{64})$') {
        throw 'No unique release archive with a GitHub SHA-256 digest.'
    }
    $SHA256 = $Matches[1]
}
if (-not $CheckOnly -and (Get-Process | Where-Object { $_.Path -eq $exe })) {
    throw 'Close BAS before installing the module.'
}
$stage = Join-Path $BasPath ('.curlpro-' + [guid]::NewGuid().ToString('N'))
if ([IO.Path]::GetDirectoryName($stage) -ne $BasPath) { throw 'Invalid staging path.' }
New-Item -ItemType Directory -Path $stage | Out-Null
try {
    $zip = Join-Path $stage 'module.zip'
    if ($latest) {
        $url = "https://github.com/int3re/curlpro-bas/releases/download/v$latest.0/$assetName"
        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $zip
    } else {
        Copy-Item -LiteralPath $ArchivePath -Destination $zip
    }
    if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $SHA256) {
        throw 'SHA-256 mismatch.'
    }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [IO.Compression.ZipFile]::OpenRead($zip)
    try {
        foreach ($entry in $archive.Entries) {
            if ($entry.FullName -cnotmatch '^CurlPro/(internal/)?[A-Za-z0-9_][A-Za-z0-9._-]*$') {
                throw 'Unexpected archive layout.'
            }
        }
        [IO.Compression.ZipFileExtensions]::ExtractToDirectory($archive, $stage)
    } finally { $archive.Dispose() }
    $new = Join-Path $stage 'CurlPro'
    $version = Get-CurlProModuleVersion $new
    if ($latest -and $version -ne $latest) { throw 'Version mismatch.' }
    if (-not (Test-Path -LiteralPath (Join-Path $new 'curlpro_bas64.dll') -PathType Leaf)) { throw 'Missing DLL.' }
    if ($version -ge [version]'1.1' -and -not (Test-Path -LiteralPath (Join-Path $new 'curlpro_core64.dll') -PathType Leaf)) { throw 'Missing core DLL.' }
    if ($version -ge [version]'1.7' -and -not (Test-Path -LiteralPath (Join-Path $new 'curlpro_panel64.dll') -PathType Leaf)) { throw 'Missing HTTP panel DLL.' }
    if ($CheckOnly -or $version -lt $current -or ($version -eq $current -and -not $Reinstall)) {
        Write-Output "CurlPro BAS installed $current, archive $version"
        return
    }
    if (-not (Test-Path -LiteralPath $custom)) { New-Item -ItemType Directory -Path $custom | Out-Null }
    $backup = $null
    if (Test-Path -LiteralPath $dest) {
        $backup = Join-Path $BasPath ("CurlPro-backup-$current-" + [guid]::NewGuid().ToString('N'))
        [IO.Directory]::Move($dest, $backup)
        Write-Output "Backup $backup"
    }
    try { [IO.Directory]::Move($new, $dest) }
    catch {
        if ($backup -and -not (Test-Path -LiteralPath $dest)) { [IO.Directory]::Move($backup, $dest) }
        throw
    }
    Write-Output "Installed CurlPro BAS $version in $dest"
} finally {
    if ([IO.Path]::GetDirectoryName($stage) -eq $BasPath -and
        [IO.Path]::GetFileName($stage) -match '^\.curlpro-[0-9a-f]{32}$') {
        Remove-Item -LiteralPath $stage -Recurse -Force
    }
}
