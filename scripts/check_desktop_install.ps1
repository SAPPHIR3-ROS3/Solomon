$ErrorActionPreference = 'Stop'
./scripts/build_desktop.ps1 -Install
$key = Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Solomon'
if ($key.DisplayName -ne 'Solomon') { throw 'Solomon application registration missing' }
$link = Join-Path ([Environment]::GetFolderPath('Programs')) 'Solomon\Solomon.lnk'
$shortcut = (New-Object -ComObject WScript.Shell).CreateShortcut($link)
if (-not (Test-Path -LiteralPath $shortcut.TargetPath)) { throw 'Solomon Start menu target missing' }
