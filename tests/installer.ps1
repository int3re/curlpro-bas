$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$installer = Join-Path $root 'Update-CurlProBAS.ps1'
$version = (Get-Content (Join-Path $root 'version.txt') -Raw).Trim()
$archive = Join-Path $root "dist\CurlPro-BAS-$version.zip"
$hash = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash
$tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\')
$bas = Join-Path $tempRoot ('curlpro-test-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $bas | Out-Null
try {
    New-Item -ItemType File -Path (Join-Path $bas 'BrowserAutomationStudio.exe') | Out-Null
    $opts = @{BasPath=$bas; ArchivePath=$archive; SHA256=$hash}
    & $installer @opts -CheckOnly
    $dest = Join-Path $bas 'custom\CurlPro'
    if (Test-Path -LiteralPath $dest) { throw 'CheckOnly wrote the module' }
    try {
        & $installer -BasPath $bas -ArchivePath $archive -SHA256 ('0' * 64)
        throw 'Wrong digest accepted'
    } catch { if ($_.Exception.Message -notmatch 'SHA-256 mismatch') { throw } }
    & $installer @opts
    $meta = Join-Path $dest 'manifest.json'
    if (-not (Test-Path -LiteralPath $meta)) { throw 'Installation failed' }
    & $installer @opts
    if (Get-ChildItem $bas -Filter 'CurlPro-backup-*') { throw 'Reinstalled the same version' }
    $marker = Join-Path $dest 'local-build.txt'
    Set-Content -LiteralPath $marker -Value 'preview'
    & $installer @opts -Reinstall -CheckOnly
    if (-not (Test-Path -LiteralPath $marker)) { throw 'CheckOnly replaced installed files' }
    & $installer @opts -Reinstall
    $backup = @(Get-ChildItem -LiteralPath $bas -Directory -Filter "CurlPro-backup-$version-*")
    if ($backup.Count -ne 1 -or (Test-Path -LiteralPath $marker) -or
        -not (Test-Path -LiteralPath (Join-Path $backup[0].FullName 'local-build.txt'))) {
        throw 'Same-version replacement did not preserve the previous build in the backup'
    }
    '{"name":"CurlPro","developer_name":"int3re","major_version":9999,"minor_version":1}' | Set-Content $meta
    & $installer @opts -Reinstall
    if ((Get-Content $meta -Raw | ConvertFrom-Json).major_version -ne 9999) { throw 'Allowed a downgrade' }
    '{"name":"CurlPro","developer_name":"int3re","major_version":0,"minor_version":1}' | Set-Content $meta
    & $installer @opts
    if (-not (Get-ChildItem $bas -Filter 'CurlPro-backup-0.1-*')) { throw 'Missing backup' }
    if (-not (Test-Path -LiteralPath (Join-Path $dest 'curlpro_bas64.dll'))) { throw 'Upgrade failed' }
    if (-not (Test-Path -LiteralPath (Join-Path $dest 'curlpro_panel64.dll'))) { throw 'HTTP panel DLL missing' }
} finally {
    if ([IO.Path]::GetDirectoryName($bas) -eq $tempRoot -and
        [IO.Path]::GetFileName($bas) -match '^curlpro-test-[0-9a-f]{32}$') {
        Remove-Item -LiteralPath $bas -Recurse -Force
    }
}
