#Requires -Version 5.1
param(
    [string]$Version = $(if ($env:SOLOMON_VERSION) { $env:SOLOMON_VERSION } else { 'latest' }),
    [switch]$SetupPathOnly,
    [switch]$ProfileOnly,
    [switch]$CloakBrowserOnly
)

$ErrorActionPreference = 'Stop'

# Make can inherit PowerShell 7's module path when launching Windows PowerShell.
# Resolve built-in modules from this host before any incompatible inherited ones.
if ($PSVersionTable.PSEdition -eq 'Desktop') {
    $env:PSModulePath = (Join-Path $PSHOME 'Modules') + [IO.Path]::PathSeparator + $env:PSModulePath
}

# The online installer is evaluated with iex, so this also permits npm.ps1/npx.ps1.
# Local files must be launched with powershell -ExecutionPolicy Bypass -File.
if ([Environment]::OSVersion.Platform -eq [PlatformID]::Win32NT) {
    try {
        Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force -ErrorAction Stop
    } catch {
        throw "[install] PowerShell execution policy setup failed: $($_.Exception.Message). A managed UserPolicy/MachinePolicy may override Process scope; inspect Get-ExecutionPolicy -List."
    }
}

$GoRequired = '1.27.3'
$NodeRequired = '22.0.0'
$DefaultServerPort = 64000
$GoRoot = Join-Path $env:USERPROFILE '.local\go'
$script:InstalledLocalGo = $false
$script:ReleaseDownload = $null
$script:Ui = $null
$GithubReleasesLatest = 'https://api.github.com/repos/SAPPHIR3-ROS3/Solomon/releases/latest'
$Marker = '# solomon-installer'
$MarkerEnd = '# /solomon-installer'

function Format-InstallerRow {
    param($Ui, [string]$Glyph, [string]$GlyphColor, [string]$Name, [string]$NameColor, [string]$Note, [string]$NoteColor)
    $off = $Ui.Colors.Off
    $gap = $Ui.Width - 4 - $Name.Length - $Note.Length
    if ($gap -lt 2) {
        $gap = 0
        $Note = ''
        $Name = $Name.Substring(0, [Math]::Min($Name.Length, [Math]::Max(1, $Ui.Width - 4)))
    }
    return "  $GlyphColor$Glyph$off $NameColor$Name$off$(' ' * $gap)$NoteColor$Note$off"
}

function Format-InstallerElapsed {
    param([double]$Seconds)
    $whole = [int][Math]::Floor($Seconds)
    if ($whole -lt 60) { return "${whole}s" }
    return '{0}m {1:00}s' -f [Math]::Floor($whole / 60), ($whole % 60)
}

function Get-InstallerUiColors {
    $escape = [string][char]27
    $colors = @{ Accent = ''; Rest = ''; Muted = ''; Ok = ''; Bad = ''; Warn = ''; Bold = ''; Title = ''; Version = ''; Off = ''; Band = $false }
    if ($env:NO_COLOR) { return $colors }
    $codes = @{ Accent = '94'; Rest = '90'; Muted = '90'; Ok = '32'; Bad = '31'; Warn = '33'; Bold = '1'; Title = '1'; Version = '90'; Off = '0' }
    $version = [Environment]::OSVersion
    $modernConsole = $version.Platform -eq [PlatformID]::Win32NT -and $version.Version.Build -ge 15063
    if ($modernConsole -or $env:WT_SESSION -or $env:COLORTERM -in @('truecolor', '24bit')) {
        $colors.Band = $true
        $codes = @{
            Accent = '38;2;59;143;209'; Rest = '38;2;23;72;117'; Muted = '38;2;128;128;128'; Ok = '38;2;46;169;125'
            Bad = '38;2;229;83;75'; Warn = '38;2;217;162;27'; Bold = '1'; Off = '0'
            Title = '1;38;2;232;229;223;48;2;8;42;84'; Version = '38;2;134;201;242;48;2;8;42;84'
        }
    }
    foreach ($name in $codes.Keys) { $colors[$name] = "$escape[$($codes[$name])m" }
    return $colors
}

function Get-InstallerUiGlyphs {
    if ($env:WT_SESSION -or [Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
        $codes = @{ Done = 0x2713; Skipped = 0x2013; Failed = 0x2717; Pending = 0xB7; Brand = 0x25C6; Filled = 0x2501; Empty = 0x2500 }
        $spinner = @(0x280B, 0x2819, 0x2839, 0x2838, 0x283C, 0x2834, 0x2826, 0x2827, 0x2807, 0x280F)
    }
    else {
        $codes = @{ Done = 0x221A; Skipped = 0x2D; Failed = 0xD7; Pending = 0xB7; Brand = 0x25A0; Filled = 0x2588; Empty = 0x2591 }
        $spinner = @(0x7C, 0x2F, 0x2D, 0x5C)
    }
    $glyphs = @{ Spinner = @($spinner | ForEach-Object { [string][char]$_ }) }
    foreach ($name in $codes.Keys) { $glyphs[$name] = [string][char]$codes[$name] }
    return $glyphs
}

$InstallerPainter = {
    param($Ui, [string]$RowSource, [string]$ElapsedSource)
    Set-Item -Path function:Format-InstallerRow -Value ([scriptblock]::Create($RowSource))
    Set-Item -Path function:Format-InstallerElapsed -Value ([scriptblock]::Create($ElapsedSource))
    $escape = [string][char]27
    $colors = $Ui.Colors
    $glyphs = $Ui.Glyphs
    $frame = 0
    $request = $null; $requested = ''; $total = 0; $previous = 0; $began = Get-Date
    while (-not $Ui.Stop) {
        [Threading.Monitor]::Enter($Ui.SyncRoot)
        try {
            if ($Ui.Active) {
                $spinner = $glyphs.Spinner[$frame % $glyphs.Spinner.Count]
                $detail = [string]$Ui.Detail
                $size = 0
                if ($Ui.File) {
                    $file = New-Object IO.FileInfo -ArgumentList $Ui.File
                    if ($file.Exists) { $size = $file.Length }
                    if ($Ui.Url -and $requested -ne $Ui.Url) {
                        $requested = $Ui.Url; $total = 0; $previous = 0; $began = Get-Date
                        try {
                            $head = [Net.HttpWebRequest]::Create($requested)
                            $head.Method = 'HEAD'
                            $request = $head.GetResponseAsync()
                        }
                        catch { $request = $null }
                    }
                    if ($request -and $request.IsCompleted) {
                        try { $total = $request.Result.ContentLength; $request.Result.Dispose() } catch { $total = 0 }
                        $request = $null
                    }
                    if ($size -lt $previous) { $began = Get-Date }
                    $previous = $size
                }
                if ($size -gt 0) {
                    $rate = $size / [Math]::Max(0.5, ((Get-Date) - $began).TotalSeconds)
                    $detail = '{0:0.0} MB/s' -f ($rate / 1e6)
                    $amount = '{0:0} MB' -f ($size / 1e6)
                    $name = [string]$Ui.Label
                    $row = $null
                    if ($total -ge $size -and $Ui.Width -ge 66) {
                        $filled = [int][Math]::Floor(20 * $size / $total)
                        $bar = $colors.Accent + ($glyphs.Filled * $filled) + $colors.Rest + ($glyphs.Empty * (20 - $filled)) + $colors.Off
                        $amount = '{0:0} / {1:0} MB' -f ($size / 1e6), ($total / 1e6)
                        $detail += ', ' + (Format-InstallerElapsed (($total - $size) / $rate + 1)) + ' left'
                        $percent = '{0,3}%' -f [int][Math]::Floor(100 * $size / $total)
                        $row = "  $($colors.Accent)$spinner$($colors.Off) $($colors.Bold)$($name.PadRight(24))$($colors.Off)$bar  $percent$(' ' * ($Ui.Width - 54 - $amount.Length))$($colors.Muted)$amount$($colors.Off)"
                    }
                    else { $row = Format-InstallerRow $Ui $spinner $colors.Accent $name $colors.Bold $amount $colors.Muted }
                }
                else {
                    $elapsed = Format-InstallerElapsed ((Get-Date) - $Ui.Started).TotalSeconds
                    $row = Format-InstallerRow $Ui $spinner $colors.Accent $Ui.Label $colors.Bold $elapsed $colors.Accent
                }
                $lines = New-Object 'System.Collections.Generic.List[string]'
                $lines.Add($row)
                if ($detail) { $lines.Add("$($colors.Muted)    $($detail.Substring(0, [Math]::Min($detail.Length, $Ui.Width - 4)))$($colors.Off)") }
                foreach ($step in $Ui.Pending) {
                    if ($lines.Count -ge $Ui.Rows - 2) { break }
                    $lines.Add("$($colors.Muted)  $($glyphs.Pending) $step$($colors.Off)")
                }
                $text = "$escape[?25l`r" + ($lines -join "$escape[K`n") + "$escape[K$escape[J`r"
                if ($lines.Count -gt 1) { $text += "$escape[$($lines.Count - 1)A" }
                [Console]::Out.Write($text)
                $Ui.Drawn = $true
                $frame++
            }
        }
        finally { [Threading.Monitor]::Exit($Ui.SyncRoot) }
        Start-Sleep -Milliseconds 100
    }
}

function Start-InstallerUi {
    param([string]$Title, [string]$Subtitle, [string[]]$Steps)
    $width = 80; $rows = 24
    try { $width = [Console]::WindowWidth; $rows = [Console]::WindowHeight } catch { $width = 80 }
    $ui = [hashtable]::Synchronized(@{
        Colors = Get-InstallerUiColors; Glyphs = Get-InstallerUiGlyphs; Encoding = [Console]::OutputEncoding
        Width = [Math]::Max(20, [Math]::Min(72, $width - 1)); Rows = [Math]::Max(5, $rows); Pending = $Steps
        Active = $false; Drawn = $false; Stop = $false; Label = ''; Detail = ''; File = ''; Url = ''; Skipped = ''; Note = ''
        Began = Get-Date; Started = Get-Date; Tail = (New-Object 'System.Collections.Generic.List[string]')
        Warnings = (New-Object 'System.Collections.Generic.List[string]')
    })
    [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding -ArgumentList $false
    $colors = $ui.Colors
    $gap = ' ' * [Math]::Max(1, $ui.Width - $Title.Length - $Subtitle.Length - 4)
    if ($colors.Band) { $header = "$($colors.Title)  $Title$gap$($colors.Version)$Subtitle  $($colors.Off)" }
    else { $header = "$($colors.Accent)$($ui.Glyphs.Brand)$($colors.Off) $($colors.Bold)$Title$($colors.Off)$gap  $($colors.Muted)$Subtitle$($colors.Off)" }
    [Console]::Out.Write("`n$header`n`n")
    $shell = [powershell]::Create()
    [void]$shell.AddScript($InstallerPainter.ToString()).AddArgument($ui).AddArgument(${function:Format-InstallerRow}.ToString()).AddArgument(${function:Format-InstallerElapsed}.ToString())
    $ui.Shell = $shell
    $ui.Handle = $shell.BeginInvoke()
    return $ui
}

function Test-InstallerUi {
    if ($env:CI -or $env:TERM -eq 'dumb') { return $false }
    try { return -not [Console]::IsOutputRedirected -and [bool]$Host.UI.SupportsVirtualTerminal } catch { return $false }
}

function Start-InstallerRow {
    param([string]$Label)
    $ui = $script:Ui
    $ui.Tail.Clear(); $ui.Warnings.Clear()
    $ui.Label = $Label; $ui.Detail = ''; $ui.File = ''; $ui.Url = ''; $ui.Skipped = ''; $ui.Note = ''
    $ui.Pending = @($ui.Pending | Where-Object { $_ -ne $Label })
    $ui.Started = Get-Date
    $ui.Active = $true
}

function Add-InstallerOutput {
    param($Record)
    $ui = $script:Ui
    if ($Record -is [System.Management.Automation.WarningRecord]) { $ui.Warnings.Add([string]$Record) }
    foreach ($line in ([string]$Record -split "[`r`n]+")) {
        $line = ($line -replace "$([char]27)\[[0-9;?]*[A-Za-z]", '' -replace '[\x00-\x1f]', ' ').TrimEnd()
        if ($line -notmatch '\w\w') { continue }
        $ui.Tail.Add($line)
        if ($ui.Tail.Count -gt 15) { $ui.Tail.RemoveAt(0) }
        $ui.Detail = $line.Trim()
    }
}

function Complete-InstallerRow {
    param([switch]$Failed)
    $ui = $script:Ui
    $colors = $ui.Colors
    [Threading.Monitor]::Enter($ui.SyncRoot)
    try {
        $ui.Active = $false
        $text = ''
        if ($ui.Drawn) { $text = "`r$([char]27)[J" }
        $ui.Drawn = $false
        $elapsed = Format-InstallerElapsed ((Get-Date) - $ui.Started).TotalSeconds
        if ($Failed) {
            $text += (Format-InstallerRow $ui $ui.Glyphs.Failed $colors.Bad $ui.Label $colors.Bold "failed after $elapsed" $colors.Bad) + "`n`n"
            foreach ($line in $ui.Tail) { $text += "  $($colors.Bad)$line$($colors.Off)`n" }
            $text += "`n"
        }
        elseif ($ui.Skipped) { $text += (Format-InstallerRow $ui $ui.Glyphs.Skipped $colors.Muted $ui.Label $colors.Muted $ui.Skipped $colors.Muted) + "`n" }
        else {
            if ($ui.Note) { $elapsed = $ui.Note }
            $text += (Format-InstallerRow $ui $ui.Glyphs.Done $colors.Ok $ui.Label '' $elapsed $colors.Muted) + "`n"
        }
        foreach ($warning in $ui.Warnings) { $text += "    $($colors.Warn)$warning$($colors.Off)`n" }
        [Console]::Out.Write($text)
    }
    finally { [Threading.Monitor]::Exit($ui.SyncRoot) }
}

function Stop-InstallerUi {
    param([switch]$Succeeded)
    $ui = $script:Ui
    if (-not $ui) { return }
    $script:Ui = $null
    $ui.Active = $false
    $ui.Stop = $true
    try { [void]$ui.Shell.EndInvoke($ui.Handle) } finally { $ui.Shell.Dispose() }
    $text = "$([char]27)[?25h"
    if ($ui.Drawn) { $text = "`r$([char]27)[J$text" }
    if ($Succeeded) {
        $colors = $ui.Colors
        $elapsed = Format-InstallerElapsed ((Get-Date) - $ui.Began).TotalSeconds
        $text += "`n$($colors.Ok)$($ui.Glyphs.Done)$($colors.Off) $($colors.Bold)Solomon is installed$($colors.Off)$($colors.Muted), $elapsed$($colors.Off)`n"
        $text += "  Restart the terminal or reload your profile, then start it:`n`n    $($colors.Accent). `$PROFILE$($colors.Off)`n    $($colors.Accent)solomon$($colors.Off)`n`n"
    }
    [Console]::Out.Write($text)
    [Console]::OutputEncoding = $ui.Encoding
}

function Invoke-InstallerCommand {
    param([string]$Command, [string[]]$Arguments)
    if (-not $script:Ui) {
        & $Command @Arguments
        return
    }
    $ErrorActionPreference = 'Continue'
    & $Command @Arguments 2>&1 | ForEach-Object { [string]$_ }
}

function Invoke-InstallerStep {
    param([string]$Step, [string]$Hint, [scriptblock]$Action, [string]$Label = $Step)
    $script:InstallOperation = $Step
    if ($script:Ui) { Start-InstallerRow $Label }
    else { Write-Host "[install] $Step" }
    try {
        if ($script:Ui) {
            & $Action 3>&1 4>&1 6>&1 | ForEach-Object { Add-InstallerOutput $_ }
            Complete-InstallerRow
        }
        else { & $Action }
    }
    catch {
        $detail = $_.Exception.Message
        $location = $_.InvocationInfo.PositionMessage
        $errorId = $_.FullyQualifiedErrorId
        if ($script:Ui) { Complete-InstallerRow -Failed }
        throw "[install] FAILED: $Step`nOperation: $script:InstallOperation`nCause: $detail`nError ID: $errorId`n$location`nNext: $Hint`nExternal command output is shown above. Installation stopped; resolve this error and rerun the same install command."
    }
}

function Get-GoSemVer {
    param([string]$Executable = 'go')
    $script:InstallOperation = 'Validate Go toolchain using go version'
    $previousToolchain = $env:GOTOOLCHAIN
    try {
        $env:GOTOOLCHAIN = 'local'
        $output = & $Executable version
        if ($LASTEXITCODE -ne 0) { throw "go version failed (exit code $LASTEXITCODE). Check the command output above and repair the Go installation." }
    } finally {
        $env:GOTOOLCHAIN = $previousToolchain
    }
    if ($output -match 'go version go(\S+)') {
        return ($Matches[1] -replace '-.*$', '')
    }
    throw "Cannot parse Go version output: $output. Check that go on PATH is a working Go toolchain."
}

function Test-VersionGe {
    param([string]$Have, [string]$Want)
    $h = [version]($Have -replace '^go', '')
    $w = [version]$Want
    return $h -ge $w
}

function Get-SolomonTempDir {
    foreach ($candidate in @($env:TEMP, $env:TMP, [System.IO.Path]::GetTempPath())) {
        if ($candidate) { return $candidate.TrimEnd('\', '/') }
    }
    throw 'no temporary directory available'
}

function Get-GoArch {
    switch ($env:PROCESSOR_ARCHITECTURE) {
        'AMD64' { return 'amd64' }
        'ARM64' { return 'arm64' }
        default {
            throw "unsupported architecture: $($env:PROCESSOR_ARCHITECTURE)"
        }
    }
}

function Get-GoWindowsArchive {
    param([string]$Arch, [string]$Destination)
    $checksums = @{
        'go1.27.3.windows-amd64.zip' = 'f26081f438319757f8a1b46d7d0b2c5ec7583d4038e485e0aa725cfde7885fff'
        'go1.27.3.windows-arm64.zip' = 'c507872ff21f8a7cd3c1c217b059c6f7271a4a9d8e692810ef9dd3e1f601197c'
    }
    $zip = "go$GoRequired.windows-$Arch.zip"
    $expected = $checksums[$zip]
    if (-not $expected) { throw "Missing SHA-256 checksum for $zip" }
    $folders = Get-ItemProperty -LiteralPath 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders' -ErrorAction SilentlyContinue
    $downloads = $folders.'{374DE290-123F-4565-9164-39C4925E467B}'
    if ($downloads) { $downloads = [Environment]::ExpandEnvironmentVariables($downloads) }
    $script:InstallOperation = "Find a verified copy of $zip"
    foreach ($directory in (@($downloads, (Join-Path $env:USERPROFILE 'Downloads'), (Get-Location).Path, (Get-SolomonTempDir)) | Where-Object { $_ } | Select-Object -Unique)) {
        $candidate = Join-Path $directory $zip
        if (-not (Test-Path -LiteralPath $candidate -PathType Leaf)) { continue }
        try {
            Copy-Item -LiteralPath $candidate -Destination $Destination -Force
            if ((Get-FileHash -LiteralPath $Destination -Algorithm SHA256).Hash -eq $expected) {
                Write-Host "Reusing verified Go archive $candidate"
                return
            }
        } catch {
            Write-Host "Unable to reuse $candidate ($($_.Exception.Message))"
            continue
        }
        Write-Host "Ignoring $candidate (SHA-256 mismatch)"
    }

    $url = "https://go.dev/dl/$zip"
    Write-Host "Downloading Go $GoRequired (windows-$Arch)..."
    $script:InstallOperation = "Download Go $GoRequired from $url to $Destination"
    $ProgressPreference = 'SilentlyContinue'
    if ($script:Ui) { $script:Ui.Url = $url; $script:Ui.File = $Destination }
    Invoke-WebRequest -Uri $url -OutFile $Destination -UseBasicParsing
    if ($script:Ui) { $script:Ui.File = '' }
    $script:InstallOperation = "Verify SHA-256 of $Destination"
    if ((Get-FileHash -LiteralPath $Destination -Algorithm SHA256).Hash -ne $expected) {
        throw "SHA-256 mismatch for $zip"
    }
}

function Expand-GoArchive {
    param(
        [string]$Archive,
        [string]$Destination,
        [int]$Workers = [Math]::Max(2, [Math]::Min(8, [Environment]::ProcessorCount))
    )
    $root = [IO.Path]::GetFullPath($Destination).TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar
    $extract = {
        param([string]$Archive, [string]$Root, [int]$Index, [int]$Workers)
        $ErrorActionPreference = 'Stop'
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $created = New-Object 'System.Collections.Generic.HashSet[string]'
        $zip = [IO.Compression.ZipFile]::OpenRead($Archive)
        try {
            $entries = $zip.Entries
            for ($position = $Index; $position -lt $entries.Count; $position += $Workers) {
                $entry = $entries[$position]
                $name = $entry.FullName
                if ($name.EndsWith('/') -or $name -match '^go/(test|api|doc)/|/testdata/|_test\.go$') { continue }
                $target = [IO.Path]::GetFullPath([IO.Path]::Combine($Root, $name))
                if (-not $target.StartsWith($Root, [StringComparison]::OrdinalIgnoreCase)) { throw "Unsafe path in Go archive: $name" }
                $directory = [IO.Path]::GetDirectoryName($target)
                if ($created.Add($directory)) { [IO.Directory]::CreateDirectory($directory) | Out-Null }
                [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, $target)
            }
        }
        finally { $zip.Dispose() }
    }
    $jobs = New-Object 'System.Collections.Generic.List[object]'
    try {
        for ($index = 0; $index -lt $Workers; $index++) {
            $shell = [powershell]::Create()
            [void]$shell.AddScript($extract.ToString()).AddArgument($Archive).AddArgument($root).AddArgument($index).AddArgument($Workers)
            $jobs.Add([pscustomobject]@{ Shell = $shell; Handle = $shell.BeginInvoke() })
        }
        foreach ($job in $jobs) {
            while (-not $job.Handle.AsyncWaitHandle.WaitOne(500)) { }
            [void]$job.Shell.EndInvoke($job.Handle)
        }
    }
    finally {
        foreach ($job in $jobs) {
            $job.Shell.Stop()
            $job.Shell.Dispose()
        }
    }
}

function Start-BackgroundDownload {
    param([string]$Url)
    $path = Join-Path (Get-SolomonTempDir) ('solomon-background-' + [guid]::NewGuid().ToString('n'))
    $shell = [powershell]::Create()
    [void]$shell.AddScript({
        param([string]$Url, [string]$Path)
        $ErrorActionPreference = 'Stop'
        $ProgressPreference = 'SilentlyContinue'
        Invoke-WebRequest -Uri $Url -OutFile $Path -UseBasicParsing
    }.ToString()).AddArgument($Url).AddArgument($path)
    return [pscustomobject]@{ Url = $Url; Path = $path; Shell = $shell; Handle = $shell.BeginInvoke() }
}

function Stop-BackgroundDownload {
    param($Download)
    if (-not $Download) { return }
    $Download.Shell.Stop()
    $Download.Shell.Dispose()
    Remove-Item -LiteralPath $Download.Path -Force -ErrorAction SilentlyContinue
}

function Receive-BackgroundDownload {
    param($Download, [string]$Url, [string]$Destination)
    if ($Download.Url -ne $Url) { return $false }
    try {
        if (-not $Download.Handle.IsCompleted) { Write-Host 'Waiting for the background download to finish...' }
        while (-not $Download.Handle.AsyncWaitHandle.WaitOne(500)) { }
        [void]$Download.Shell.EndInvoke($Download.Handle)
        Move-Item -LiteralPath $Download.Path -Destination $Destination
        return $true
    }
    catch {
        Write-Host "Background download failed: $($_.Exception.GetBaseException().Message). Downloading again..."
        return $false
    }
}

function Start-ReleaseDownload {
    try {
        Resolve-InstallVersion
        $asset = "solomon-$Version-windows-$(Get-GoArch).exe"
        $script:ReleaseDownload = Start-BackgroundDownload "https://github.com/SAPPHIR3-ROS3/Solomon/releases/download/$Version/$asset"
        Write-Host "Downloading $asset in the background..."
    }
    catch { Write-Host "Background download unavailable: $($_.Exception.Message). Solomon will be downloaded later." }
}

function Install-GoWindows {
    $arch = Get-GoArch
    $zip = "go$GoRequired.windows-$arch.zip"
    $parent = Split-Path $GoRoot -Parent
    New-Item -ItemType Directory -Force -Path $parent | Out-Null
    $tmp = Join-Path $parent ".solomon-go-$([guid]::NewGuid().ToString('n'))"
    New-Item -ItemType Directory -Force -Path $tmp | Out-Null
    try {
        $zipPath = Join-Path $tmp $zip
        Get-GoWindowsArchive -Arch $arch -Destination $zipPath
        $script:InstallOperation = "Extract Go archive $zipPath into $tmp"
        Write-Host "Extracting Go $GoRequired..."
        Expand-GoArchive -Archive $zipPath -Destination $tmp
        $ver = Get-GoSemVer (Join-Path $tmp 'go\bin\go.exe')
        if ($ver -ne $GoRequired) { throw "Expected Go $GoRequired, extracted Go $ver" }
        $script:InstallOperation = "Replace Go toolchain at $GoRoot (backup and rollback enabled)"
        $goBackup = Join-Path $parent ('.go-backup-' + [guid]::NewGuid().ToString('n'))
        if (Test-Path -LiteralPath $GoRoot) { Move-Item -LiteralPath $GoRoot -Destination $goBackup }
        try { Move-Item -LiteralPath (Join-Path $tmp 'go') -Destination $GoRoot }
        catch {
            if (Test-Path -LiteralPath $goBackup) { Move-Item -LiteralPath $goBackup -Destination $GoRoot }
            throw
        }
        if (Test-Path -LiteralPath $goBackup) { Remove-Item -LiteralPath $goBackup -Recurse -Force }
    }
    finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
    $env:Path = "$(Join-Path $GoRoot 'bin');$env:Path"
    $script:InstalledLocalGo = $true
}

function Get-LatestReleaseTag {
    $script:InstallOperation = "Resolve latest Solomon release using $GithubReleasesLatest"
    $headers = @{ 'User-Agent' = 'solomon-installer' }
    $resp = Invoke-RestMethod -Uri $GithubReleasesLatest -Headers $headers -UseBasicParsing
    $tag = [string]$resp.tag_name
    if ([string]::IsNullOrWhiteSpace($tag)) {
        throw "GitHub response from $GithubReleasesLatest contains no release tag_name. Check that a published release exists; inspect the API response for rate limiting or proxy errors."
    }
    return $tag.Trim()
}

function Resolve-InstallVersion {
    if ($Version -ne 'latest') {
        return
    }
    $script:Version = Get-LatestReleaseTag
    Write-Host "Latest release: $Version"
}

function Install-ReleaseAsset {
    param([string]$Name = 'solomon')
    $arch = Get-GoArch
    $asset = "$Name-$Version-windows-$arch.exe"
    $url = "https://github.com/SAPPHIR3-ROS3/Solomon/releases/download/$Version/$asset"
    $binDir = Get-GoInstallBinDir
    $target = Join-Path $binDir "$Name.exe"
    New-Item -ItemType Directory -Force -Path $binDir | Out-Null
    Write-Host "Downloading Solomon release asset $asset..."
    $script:InstallOperation = "Download Solomon asset $url to $target"
    $ProgressPreference = 'SilentlyContinue'
    $maxAttempts = 15
    $tmp = Join-Path $binDir ('.solomon-download-' + [guid]::NewGuid().ToString('n'))
    try {
    if ($script:Ui -and $script:ReleaseDownload) { $script:Ui.Url = $url; $script:Ui.File = $script:ReleaseDownload.Path }
    $ready = $script:ReleaseDownload -and (Receive-BackgroundDownload -Download $script:ReleaseDownload -Url $url -Destination $tmp)
    if ($script:Ui) { $script:Ui.Url = $url; $script:Ui.File = $tmp }
    for ($attempt = 1; -not $ready -and $attempt -le $maxAttempts; $attempt++) {
        try {
            Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing
            break
        } catch {
            if ($attempt -ge $maxAttempts) {
                throw "Failed to download $asset after $maxAttempts attempts from $url. Last cause: $($_.Exception.Message)"
            }
            Write-Host "Download failed (attempt $attempt/$maxAttempts): $($_.Exception.Message). URL: $url. Retrying..."
            Start-Sleep -Seconds 2
        }
    }
    if ($script:Ui) { $script:Ui.File = '' }
    $checksumsUrl = "https://github.com/SAPPHIR3-ROS3/Solomon/releases/download/$Version/checksums.txt"
    $checksumsPath = Join-Path (Get-SolomonTempDir) ("solomon-checksums-" + [guid]::NewGuid().ToString('n'))
    try {
        $script:InstallOperation = "Download checksum manifest $checksumsUrl"
        Invoke-WebRequest -Uri $checksumsUrl -OutFile $checksumsPath -UseBasicParsing
        $script:InstallOperation = "Verify SHA-256 of $asset using $checksumsUrl"
        $expected = $null
        Get-Content $checksumsPath | ForEach-Object {
            if ($_ -match '^(\S+)\s+\*?(.+)$') {
                if ($Matches[2].Trim() -eq $asset) { $expected = $Matches[1].ToLower() }
            }
        }
        if (-not $expected) {
            throw "checksums: no entry for $asset in checksums.txt"
        }
        $actual = (Get-FileHash $tmp -Algorithm SHA256).Hash.ToLower()
        if ($expected -ne $actual) {
            throw "checksum mismatch for $asset (expected $expected, got $actual)"
        }
    } finally {
        Remove-Item -Force $checksumsPath -ErrorAction SilentlyContinue
    }
    $backup = "$target.$([guid]::NewGuid().ToString('n')).bak"
    $script:InstallOperation = "Replace Solomon binary at $target (backup: $backup)"
    if ((Get-Item -LiteralPath $tmp).Length -eq 0) { throw 'Downloaded binary is empty' }
    $installed = $false
    try {
        if (Test-Path -LiteralPath $target) { Move-Item -LiteralPath $target -Destination $backup }
        try { Move-Item -LiteralPath $tmp -Destination $target; $installed = $true }
        catch {
            if (Test-Path -LiteralPath $backup) {
                try { Move-Item -LiteralPath $backup -Destination $target }
                catch { throw "Binary rollback failed; original retained at $backup. $($_.Exception.Message)" }
            }
            throw
        }
    }
    finally {
        Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue
        # The backup is empty after restoration, or obsolete after success.
        if ($installed) { Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue }
    }
    } finally { Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue }
}

function Ensure-Go {
    Update-InstallerProcessPath
    $goCmd = Get-Command go -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    $localGo = Join-Path $GoRoot 'bin\go.exe'
    $programFilesGo = if ($env:ProgramFiles) { Join-Path $env:ProgramFiles 'Go\bin\go.exe' }
    $candidates = @($goCmd.Source, $localGo, $programFilesGo) | Where-Object { $_ } | Select-Object -Unique
    foreach ($candidate in $candidates) {
        if (-not (Test-Path -LiteralPath $candidate -PathType Leaf)) { continue }
        try { $ver = Get-GoSemVer $candidate }
        catch {
            Write-Host "Unable to use $candidate ($($_.Exception.Message))"
            continue
        }
        if (Test-VersionGe -Have $ver -Want $GoRequired) {
            $env:Path = "$(Split-Path $candidate -Parent);$env:Path"
            $script:InstalledLocalGo = $candidate -ieq $localGo
            Write-Host "Go $ver OK ($candidate)"
            if ($script:Ui) { $script:Ui.Skipped = 'already installed' }
            Ensure-GoBinInPath
            return
        }
        Write-Host "Go $ver at $candidate is older than $GoRequired"
    }
    Install-GoWindows
    $ver = Get-GoSemVer
    if (-not (Test-VersionGe -Have $ver -Want $GoRequired)) {
        throw "Go install failed (got $ver)"
    }
    Write-Host "Go $ver ready"
    Ensure-GoBinInPath
}

function Ensure-Node {
    $nodeCmd = Get-Command node -ErrorAction SilentlyContinue
    if ($nodeCmd) {
        $script:InstallOperation = "Validate Node.js runtime $($nodeCmd.Source) using node --version"
        $output = node --version
        if ($LASTEXITCODE -ne 0) { throw "node --version failed (exit code $LASTEXITCODE; executable: $($nodeCmd.Source)). Check the command output above and repair Node.js." }
        $ver = ([string]$output).Trim()
        $normalized = $ver.TrimStart('v') -replace '-.*$', ''
        if ((Test-VersionGe -Have $normalized -Want $NodeRequired)) {
            Write-Host "Node $ver OK (>= $NodeRequired)"
            return
        }
        Write-Host "Node $ver is older than $NodeRequired; upgrading..."
    }

    if ($nodeCmd) {
        Write-Host 'Installing Node.js LTS via winget...'
    }
    else {
        Write-Host 'Node not found; installing LTS via winget...'
    }
    $winget = Get-Command winget -ErrorAction SilentlyContinue
    if (-not $winget) {
        throw 'winget not found; install Node.js LTS from https://nodejs.org/en/download/'
    }

    $script:InstallOperation = 'Install Node.js LTS using winget package OpenJS.NodeJS.LTS'
    & winget install --id OpenJS.NodeJS.LTS -e --accept-source-agreements --accept-package-agreements
    if ($LASTEXITCODE -ne 0) { throw "Node.js LTS installation via winget failed (exit code $LASTEXITCODE). See the winget error above; check package agreements, source access and installer permissions." }

    $nodeDirs = @(
        (Join-Path $env:ProgramFiles 'nodejs')
        (Join-Path ${env:ProgramFiles(x86)} 'nodejs')
    )
    foreach ($dir in $nodeDirs) {
        if (Test-Path $dir) {
            Add-UserPathEntry $dir
            break
        }
    }

    if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
        foreach ($dir in $nodeDirs) {
            $nodeExe = Join-Path $dir 'node.exe'
            if (Test-Path $nodeExe) {
                $env:Path = "$dir;$env:Path"
                break
            }
        }
    }

    if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
        throw 'Node install failed; restart the terminal or install manually from https://nodejs.org/'
    }

    $ver = ((node --version).Trim()).TrimStart('v') -replace '-.*$', ''
    if (-not (Test-VersionGe -Have $ver -Want $NodeRequired)) {
        throw "Node install failed (got $ver; need >= $NodeRequired)"
    }
    Write-Host "Node $ver ready"
}

function Test-CloakBrowserReady {
    if (-not (Get-Command node -ErrorAction SilentlyContinue)) { return $false }
    try {
        $nodeVersion = ((node --version).Trim()).TrimStart('v') -replace '-.*$', ''
        if ($LASTEXITCODE -ne 0 -or -not (Test-VersionGe -Have $nodeVersion -Want $NodeRequired)) { return $false }
    } catch { return $false }
    $solomonHome = if ($env:SOLOMON_HOME) { $env:SOLOMON_HOME } else { Join-Path $env:USERPROFILE '.solomon' }
    $cloakDir = Join-Path $solomonHome 'cloakbrowser'
    $cloakCache = Join-Path $cloakDir 'cache'
    if (-not (Test-Path (Join-Path $cloakDir 'node_modules/cloakbrowser/package.json'))) { return $false }
    if (-not (Test-Path (Join-Path $cloakDir 'node_modules/playwright-core/package.json'))) { return $false }
    $browser = Get-ChildItem -Path $cloakCache -Recurse -File -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -in @('chrome.exe', 'chrome-headless-shell.exe', 'Chromium.exe', 'chromium.exe') } |
        Select-Object -First 1
    return $null -ne $browser
}

function Set-CloakBrowserDownloadTimeout {
    param([string]$CloakDir)

    # The official npm wrapper hard-codes a ten-minute total download timeout.
    # A 500+ MB archive can exceed that on slower connections. Adapt only this
    # constant; leave the wrapper's mirrors, verification and extraction intact.
    $path = Join-Path $CloakDir 'node_modules/cloakbrowser/dist/download.js'
    $script:InstallOperation = "Adapt CloakBrowser download timeout in $path"
    $source = [IO.File]::ReadAllText($path)
    $pattern = '(?m)^const DOWNLOAD_TIMEOUT_MS = ([0-9_]+);[^\r\n]*'
    $matches = [regex]::Matches($source, $pattern)
    if ($matches.Count -ne 1) {
        throw 'CloakBrowser download timeout format changed; cannot safely extend it. Please report this installer compatibility error.'
    }
    if ([long]($matches[0].Groups[1].Value.Replace('_', '')) -ge 3600000) { return }
    $source = [regex]::Replace($source, $pattern, 'const DOWNLOAD_TIMEOUT_MS = 3600000; // Solomon installer: allow slow connections (60 minutes)')
    [IO.File]::WriteAllText($path, $source, (New-Object System.Text.UTF8Encoding -ArgumentList $false))
}

function Install-CloakBrowser {
    if (Test-CloakBrowserReady) {
        if ($script:Ui) { $script:Ui.Skipped = 'already installed' }
        return
    }
    Ensure-Node
    if (-not (Get-Command npm -ErrorAction SilentlyContinue) -or -not (Get-Command npx -ErrorAction SilentlyContinue)) {
        throw 'npm and npx are required to install the official CloakBrowser wrapper'
    }
    $solomonHome = if ($env:SOLOMON_HOME) { $env:SOLOMON_HOME } else { Join-Path $env:USERPROFILE '.solomon' }
    $cloakDir = Join-Path $solomonHome 'cloakbrowser'
    $cloakCache = Join-Path $cloakDir 'cache'
    New-Item -ItemType Directory -Force -Path $cloakDir, $cloakCache | Out-Null
    Write-Host 'Installing the official CloakBrowser wrapper...'
    Push-Location $cloakDir
    try {
        $script:InstallOperation = "Install npm packages cloakbrowser and playwright-core in $cloakDir"
        Invoke-InstallerCommand npm @('install', '--ignore-scripts', '--no-audit', '--no-fund', 'cloakbrowser@0.6.5', 'playwright-core')
        if ($LASTEXITCODE -ne 0) { throw "npm install cloakbrowser failed (exit code $LASTEXITCODE). See the npm error above for registry, proxy, certificate, permissions or disk-space details." }
        Set-CloakBrowserDownloadTimeout -CloakDir $cloakDir
        $hadPreviousCache = Test-Path Env:CLOAKBROWSER_CACHE_DIR
        $previousCache = $env:CLOAKBROWSER_CACHE_DIR
        $env:CLOAKBROWSER_CACHE_DIR = $cloakCache
        try {
            Write-Host 'Downloading CloakBrowser (up to 60 minutes per server on slow connections)...'
            for ($attempt = 1; $attempt -le 3; $attempt++) {
                $script:InstallOperation = "Download, verify and extract CloakBrowser into $cloakCache (attempt $attempt/3; timeout 60 minutes per server)"
                Invoke-InstallerCommand npx @('--no-install', 'cloakbrowser', 'install')
                if ($LASTEXITCODE -eq 0) { break }
                if ($attempt -eq 3) {
                    throw "CloakBrowser download failed after 3 attempts (npx exit code $LASTEXITCODE; cache: $cloakCache). See the CloakBrowser output above: aborted means cancellation/timeout; HTTP, certificate, checksum and extraction errors have different causes. Check the reported error and rerun the same Solomon install command."
                }
                Write-Host "CloakBrowser download failed (attempt $attempt/3, npx exit code $LASTEXITCODE). See the error above; retrying in 5 seconds..."
                Start-Sleep -Seconds 5
            }
        }
        finally {
            if ($hadPreviousCache) {
                $env:CLOAKBROWSER_CACHE_DIR = $previousCache
            }
            else {
                Remove-Item Env:CLOAKBROWSER_CACHE_DIR -ErrorAction SilentlyContinue
            }
        }
    }
    finally {
        Pop-Location
    }
    Write-Host "CloakBrowser ready: $cloakDir"
}

function Get-InstallerServerPort {
    param([string]$ConfigPath)

    $raw = [string]$env:SOLOMON_SERVER_PORT
    if ([string]::IsNullOrWhiteSpace($raw) -and (Test-Path $ConfigPath)) {
        $inTable = $false
        foreach ($line in Get-Content -Path $ConfigPath) {
            if ($line -match '^\s*\[') {
                $inTable = $true
                break
            }
            if (-not $inTable -and $line -match '^\s*server_port\s*=\s*(\d+)') {
                $raw = $Matches[1]
                break
            }
        }
    }
    if ([string]::IsNullOrWhiteSpace($raw)) {
        $raw = [string]$DefaultServerPort
    }
    $port = 0
    if (-not [int]::TryParse($raw.Trim(), [ref]$port) -or $port -lt 1 -or $port -gt 65535) {
        throw "SOLOMON_SERVER_PORT must be a TCP port between 1 and 65535 (received '$raw'; config: $ConfigPath). Correct the environment variable or the top-level server_port setting."
    }
    return $port
}

function Test-TopLevelTomlScalar {
    param(
        [string]$Path,
        [string]$Key
    )

    if (-not (Test-Path $Path)) {
        return $false
    }
    $keyPattern = '^\s*' + [regex]::Escape($Key) + '\s*='
    foreach ($line in Get-Content -Path $Path) {
        if ($line -match '^\s*\[') {
            return $false
        }
        if ($line -match $keyPattern) {
            return $true
        }
    }
    return $false
}

function Set-TomlScalar {
    param(
        [string]$Path,
        [string]$Key,
        [string]$Value
    )

    $parent = Split-Path -Parent $Path
    New-Item -ItemType Directory -Force -Path $parent | Out-Null
    $lines = if (Test-Path $Path) { @(Get-Content -Path $Path) } else { @() }
    $replacement = "$Key = $Value"
    $result = New-Object 'System.Collections.Generic.List[string]'
    $updated = $false
    $inTable = $false
    $keyPattern = '^\s*' + [regex]::Escape($Key) + '\s*='
    foreach ($line in $lines) {
        if ($line -match '^\s*\[') {
            if (-not $updated) {
                $result.Add($replacement)
                $updated = $true
            }
            $inTable = $true
            $result.Add($line)
            continue
        }
        if ($line -match $keyPattern) {
            if (-not $inTable -and -not $updated) {
                $result.Add($replacement)
                $updated = $true
                continue
            }
            if (-not $inTable) { continue }
        }
        $result.Add($line)
    }
    if (-not $updated) {
        $result.Add($replacement)
    }
    $encoding = New-Object System.Text.UTF8Encoding -ArgumentList $false
    [System.IO.File]::WriteAllText($Path, (($result -join [Environment]::NewLine) + [Environment]::NewLine), $encoding)
}

function Ensure-McpWebConfig {
    param([string]$SolomonHome)

    $path = Join-Path $SolomonHome 'mcp.json'
    $script:InstallOperation = "Read and update MCP configuration $path"
    New-Item -ItemType Directory -Force -Path $SolomonHome | Out-Null
    if (Test-Path $path) {
        $document = Get-Content -Path $path -Raw | ConvertFrom-Json
    } else {
        $document = [pscustomobject]@{}
    }
    $serversProperty = $document.PSObject.Properties['mcpServers']
    if (-not $serversProperty) {
        $document | Add-Member -NotePropertyName 'mcpServers' -NotePropertyValue ([pscustomobject]@{})
    }
    $servers = $document.mcpServers
    if (-not $servers -or -not $servers.PSObject) {
        throw 'mcp.json: mcpServers must be an object'
    }
    $defaults = [ordered]@{
        'exa-web' = [pscustomobject]@{
            type = 'streamable-http'
            url = 'https://mcp.exa.ai/mcp'
            internal = $true
            adapter = 'exa'
            allow = @('web_search_exa', 'web_fetch_exa')
        }
        'parallel-web' = [pscustomobject]@{
            type = 'streamable-http'
            url = 'https://search.parallel.ai/mcp'
            internal = $true
            adapter = 'parallel'
            allow = @('web_search', 'web_fetch')
        }
    }
    foreach ($entry in $defaults.GetEnumerator()) {
        $servers | Add-Member -NotePropertyName $entry.Key -NotePropertyValue $entry.Value -Force
    }
    $json = $document | ConvertTo-Json -Depth 10
    $encoding = New-Object System.Text.UTF8Encoding -ArgumentList $false
    [System.IO.File]::WriteAllText($path, ($json + [Environment]::NewLine), $encoding)
}

function Configure-RuntimeDefaults {
    $solomonHome = if ($env:SOLOMON_HOME) { $env:SOLOMON_HOME } else { Join-Path $env:USERPROFILE '.solomon' }
    $configPath = Join-Path $solomonHome 'config.toml'
    New-Item -ItemType Directory -Force -Path $solomonHome | Out-Null
    if (-not (Test-Path $configPath)) {
        [System.IO.File]::WriteAllText($configPath, '', (New-Object System.Text.UTF8Encoding -ArgumentList $false))
    }
    $script:InstallOperation = "Validate server port and update runtime settings in $configPath"
    $port = Get-InstallerServerPort -ConfigPath $configPath
    Set-TomlScalar -Path $configPath -Key 'server_port' -Value ([string]$port)
    if (-not (Test-TopLevelTomlScalar -Path $configPath -Key 'web_search_engine')) {
        Set-TomlScalar -Path $configPath -Key 'web_search_engine' -Value '"internal"'
    }
    Ensure-McpWebConfig -SolomonHome $solomonHome
    Write-Host 'Solomon web backend: internal (Exa/Parallel + CloakBrowser fallback)'
    Write-Host "Solomon server port: $port"
}

function Get-GoInstallBinDir {
    $script:InstallOperation = 'Resolve installation directory using go env GOBIN/GOPATH'
    $gobinOutput = go env GOBIN
    if ($LASTEXITCODE -ne 0) { throw "go env GOBIN failed (exit code $LASTEXITCODE). Check the Go installation and the error above." }
    $gobin = ([string]$gobinOutput).Trim()
    if ($gobin) {
        return $gobin
    }
    $gopathOutput = go env GOPATH
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace([string]$gopathOutput)) { throw "go env GOPATH failed or returned an empty directory (exit code $LASTEXITCODE). Check the Go environment and the error above." }
    return Join-Path (([string]$gopathOutput -split ';')[0]) 'bin'
}

function Ensure-GoBinInPath {
    $binDir = Get-GoInstallBinDir
    New-Item -ItemType Directory -Force -Path $binDir | Out-Null
    Add-UserPathEntry $binDir
    $sessionParts = $env:Path -split ';' | Where-Object {
        $_ -and $_.Trim() -ne '' -and $_.Trim().TrimEnd('\') -ine $binDir
    }
    $env:Path = if ($sessionParts.Count -gt 0) { "$binDir;" + ($sessionParts -join ';') } else { $binDir }
}

function Add-UserPathEntry {
    param([string]$Entry)
    if ([string]::IsNullOrWhiteSpace($Entry)) { return }
    $Entry = $Entry.Trim().TrimEnd('\')
    $script:InstallOperation = "Persist user PATH entry $Entry"
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $userParts = @()
    if ($userPath) {
        $userParts = $userPath -split ';' | Where-Object {
            $_ -and $_.Trim() -ne '' -and $_.Trim().TrimEnd('\') -ine $Entry
        }
    }
    $newUserPath = if ($userParts.Count -gt 0) { "$Entry;" + ($userParts -join ';') } else { $Entry }
    if ($userPath -ne $newUserPath) {
        [Environment]::SetEnvironmentVariable('Path', $newUserPath, 'User')
        Write-Host "Ensured user PATH includes: $Entry"
    }
}

function Update-InstallerProcessPath {
    # WinGet updates the registry PATH, but this PowerShell process keeps its old copy.
    # Preserve session-only entries (including a freshly installed local Go).
    $parts = New-Object 'System.Collections.Generic.List[string]'
    foreach ($pathValue in @(
        $env:Path,
        [Environment]::GetEnvironmentVariable('Path', 'User'),
        [Environment]::GetEnvironmentVariable('Path', 'Machine')
    )) {
        foreach ($entry in ($pathValue -split ';')) {
            if ([string]::IsNullOrWhiteSpace($entry)) { continue }
            $expanded = [Environment]::ExpandEnvironmentVariables($entry.Trim())
            if (-not ($parts | Where-Object { $_.TrimEnd('\') -ieq $expanded.TrimEnd('\') })) {
                $parts.Add($expanded)
            }
        }
    }
    $env:Path = $parts -join ';'
}

function Find-MakeExecutable {
    $command = Get-Command make -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($command) { return $command.Source }

    $roots = @(
        if ($env:LOCALAPPDATA) { Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet' }
        if ($env:ProgramFiles) { Join-Path $env:ProgramFiles 'WinGet' }
        if (${env:ProgramFiles(x86)}) { Join-Path ${env:ProgramFiles(x86)} 'WinGet' }
    )
    foreach ($wingetRoot in $roots) {
        $link = Join-Path $wingetRoot 'Links\make.exe'
        if (Test-Path -LiteralPath $link -PathType Leaf) { return $link }

        $packages = Join-Path $wingetRoot 'Packages'
        if (-not (Test-Path -LiteralPath $packages -PathType Container)) { continue }
        foreach ($package in (Get-ChildItem -LiteralPath $packages -Directory -Filter 'ezwinports.make_*')) {
            $binary = Get-ChildItem -LiteralPath $package.FullName -Recurse -File -Filter 'make.exe' | Select-Object -First 1
            if ($binary) { return $binary.FullName }
        }
    }
}

function Get-WinGetMakeScope {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    try {
        $principal = [Security.Principal.WindowsPrincipal]::new($identity)
        if ($principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
            return 'machine'
        }
        return 'user'
    } finally {
        $identity.Dispose()
    }
}

function Ensure-Make {
    Update-InstallerProcessPath
    $makePath = Find-MakeExecutable
    if ($makePath -and $script:Ui) { $script:Ui.Skipped = 'already installed' }
    if (-not $makePath) {
        Write-Host 'make not found; installing ezwinports.make via winget...'
        $winget = Get-Command winget -ErrorAction SilentlyContinue
        if (-not $winget) {
            throw 'winget not found; install GNU Make manually or install App Installer from the Microsoft Store'
        }

        $scope = Get-WinGetMakeScope
        $script:InstallOperation = "Install GNU Make using winget package ezwinports.make (scope: $scope)"
        & winget install --id ezwinports.make -e --scope $scope --accept-source-agreements --accept-package-agreements
        $wingetExit = $LASTEXITCODE

        Update-InstallerProcessPath
        $wingetLinks = Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Links'
        if (Test-Path -LiteralPath $wingetLinks -PathType Container) {
            $env:Path = "$wingetLinks;$env:Path"
        }
        $makePath = Find-MakeExecutable
        if (-not $makePath) {
            if ($wingetExit -ne 0) { throw "GNU Make installation via winget failed (exit code $wingetExit)" }
            throw 'winget completed but make.exe is unavailable in PATH, WinGet Links and WinGet Packages'
        }
        if ((Split-Path $makePath -Parent) -ieq $wingetLinks) {
            Add-UserPathEntry $wingetLinks
        }
    }

    $script:InstallOperation = "Validate GNU Make at $makePath"
    & $makePath --version | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "GNU Make cannot run (make --version failed; exit code $LASTEXITCODE; executable: $makePath). Check the command output above." }
    $env:Path = "$(Split-Path $makePath -Parent);$env:Path"
    Write-Host "make ready ($makePath)"
}

function Get-GoInstallBinProfileBlock {
    return @"
$Marker
`$goBin = Join-Path `$env:USERPROFILE '.local\go\bin'
if ((Test-Path `$goBin) -and (`$env:Path -notlike "*`$goBin*")) { `$env:Path = "`$goBin;" + `$env:Path }
`$goInstallBin = (go env GOBIN).Trim()
if (-not `$goInstallBin) {
    `$goInstallBin = Join-Path (((go env GOPATH) -split ';')[0]) 'bin'
}
if (Test-Path `$goInstallBin) {
    `$sessionParts = `$env:Path -split ';' | Where-Object {
        `$_ -and `$_.Trim() -ne '' -and `$_.Trim().TrimEnd('\') -ine `$goInstallBin
    }
    `$env:Path = if (`$sessionParts.Count -gt 0) { "`$goInstallBin;" + (`$sessionParts -join ';') } else { `$goInstallBin }
}
$MarkerEnd
"@
}

function Remove-SolomonInstallerProfileBlocks {
    param([string]$Content)

    if ([string]::IsNullOrEmpty($Content)) {
        return ''
    }
    $begin = [regex]::Escape($Marker)
    $end = [regex]::Escape($MarkerEnd)
    while ($Content -match [regex]::Escape($Marker)) {
        if ($Content -match "(?s)(?:^|\r?\n)${begin}[\s\S]*?${end}") {
            $Content = [regex]::Replace($Content, "(?s)(?:^|\r?\n)${begin}[\s\S]*?${end}", '', 1)
            continue
        }
        $Content = [regex]::Replace($Content, "(?s)(?:^|\r?\n)${begin}.*", '', 1)
    }
    return $Content.TrimEnd()
}

function Test-SolomonInstallerProfileBlockCurrent {
    param([string]$ProfilePath)

    $expected = (Get-GoInstallBinProfileBlock).Trim()
    if (-not (Test-Path -LiteralPath $ProfilePath)) { return $false }
    $content = Get-Content -LiteralPath $ProfilePath -Raw -ErrorAction Stop
    if ([string]::IsNullOrEmpty($content)) {
        return $false
    }
    $begin = [regex]::Escape($Marker)
    $end = [regex]::Escape($MarkerEnd)
    if ($content -match "(?s)${begin}[\s\S]*?${end}") {
        return ($Matches[0].Trim() -eq $expected)
    }
    return $false
}

function Install-GoInstallBinProfileBlock {
    param([string]$ProfilePath)

    if (Test-SolomonInstallerProfileBlockCurrent -ProfilePath $ProfilePath) {
        Write-Host "PowerShell profile already includes Solomon PATH block: $ProfilePath"
        return
    }

    $block = (Get-GoInstallBinProfileBlock).Trim()
    $existingContent = if (Test-Path -LiteralPath $ProfilePath) { Get-Content -LiteralPath $ProfilePath -Raw -ErrorAction Stop } else { '' }
    $content = Remove-SolomonInstallerProfileBlocks $existingContent
    if ([string]::IsNullOrWhiteSpace($content)) {
        Set-Content -Path $ProfilePath -Value $block -NoNewline
    } else {
        Set-Content -Path $ProfilePath -Value ($content.TrimEnd() + "`n`n" + $block) -NoNewline
    }
    Write-Host "Updated PowerShell profile: $ProfilePath"
}

function Update-PowerShellProfile {
    $profile = $PROFILE.CurrentUserAllHosts
    if (-not $profile) {
        $profile = Join-Path ([Environment]::GetFolderPath('MyDocuments')) 'PowerShell\profile.ps1'
    }
    $script:InstallOperation = "Update PowerShell profile $profile"
    $profileDir = Split-Path $profile -Parent
    if (-not (Test-Path $profileDir)) {
        New-Item -ItemType Directory -Force -Path $profileDir | Out-Null
    }
    if (-not (Test-Path $profile)) {
        New-Item -ItemType File -Force -Path $profile | Out-Null
    }

    Install-GoInstallBinProfileBlock -ProfilePath $profile
}

function Setup-Shell {
    if ($script:InstalledLocalGo) {
        Add-UserPathEntry (Join-Path $GoRoot 'bin')
        $goBin = Join-Path $GoRoot 'bin'
        $sessionParts = $env:Path -split ';' | Where-Object {
            $_ -and $_.Trim() -ne '' -and $_.Trim().TrimEnd('\') -ine $goBin
        }
        $env:Path = if ($sessionParts.Count -gt 0) { "$goBin;" + ($sessionParts -join ';') } else { $goBin }
    }

    Ensure-GoBinInPath

    Update-PowerShellProfile

    Write-Host 'Restart the terminal or run: . $PROFILE'
}

function Install-Solomon {
    Resolve-InstallVersion
    Ensure-GoBinInPath
    $installedCLI = Join-Path (Get-GoInstallBinDir) 'solomon.exe'
    $installedDesktop = Join-Path (Get-GoInstallBinDir) 'solomon-desktop.exe'
    $script:InstallOperation = "Check for running Solomon processes before replacing $installedCLI and $installedDesktop"
    $running = Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object {
        $_.ExecutablePath -ieq $installedCLI -or $_.ExecutablePath -ieq $installedDesktop
    }
    if ($running) { throw 'Solomon is running. Use solomon upgrade for a coordinated update, or close Solomon before reinstalling.' }
    $previousCLI = $null
    $hadPreviousCLI = Test-Path -LiteralPath $installedCLI
    if ($hadPreviousCLI) {
        $previousCLI = "$installedCLI.$([guid]::NewGuid().ToString('n')).reinstall-backup"
        Copy-Item -LiteralPath $installedCLI -Destination $previousCLI
    }
    $installationSucceeded = $false
    try {
    Write-Host "Installing solomon ($Version)..."
    Install-ReleaseAsset
    $binDir = Get-GoInstallBinDir
    $bin = Join-Path $binDir 'solomon.exe'
    if (Test-Path $bin) {
        Write-Host "solomon installed: $bin"
        $stream = [System.IO.File]::OpenRead($bin)
        try {
            $mz = ($stream.ReadByte() -eq 0x4D) -and ($stream.ReadByte() -eq 0x5A)
        } finally { $stream.Close() }
        if (-not $mz) { throw "Solomon desktop setup failed: downloaded CLI $bin has no Windows MZ executable header. It is corrupt or is not a Windows executable." }
        $script:InstallOperation = "Provision desktop application and OS registration using $bin init"
        Invoke-InstallerCommand $bin @('init')
        if (-not $? -or $LASTEXITCODE -ne 0) { throw "Solomon desktop setup failed (solomon init exit code $LASTEXITCODE). See the error above for desktop download, checksum, WebView2 or registration details. CLI: $bin" }
        $script:InstallOperation = "Validate installed CLI using $bin version --binary"
        & $bin version --binary
        if ($LASTEXITCODE -ne 0) { throw "Installed Solomon version check failed (exit code $LASTEXITCODE; binary: $bin). See the command output above." }
        try {
            Invoke-InstallerCommand $bin @('install-permission-helper')
            if ($LASTEXITCODE -ne 0) { Write-Warning "Agent Permissions unchanged. The signed helper may require a newer Solomon release or administrator authorization." }
        } catch {
            Write-Warning "Agent Permissions unchanged. $($_.Exception.Message)"
        } finally {
            # The CLI version check succeeded. The optional helper must not change the installer exit code.
            $global:LASTEXITCODE = 0
        }
        $cmd = Get-Command solomon -ErrorAction SilentlyContinue
        if ($cmd) {
            Write-Host "solomon on PATH: $($cmd.Source)"
        }
    }
    else {
        throw "solomon binary expected at $bin"
    }
    $installationSucceeded = $true
    } catch {
        $installationFailure = $_
        try {
            if (Test-Path -LiteralPath $installedCLI) { Remove-Item -LiteralPath $installedCLI -Force }
            if ($hadPreviousCLI) { Move-Item -LiteralPath $previousCLI -Destination $installedCLI }
        } catch {
            throw "CLI rollback failed; original retained at $previousCLI. Installation: $installationFailure; recovery: $_"
        }
        throw $installationFailure
    } finally {
        if ($installationSucceeded -and $previousCLI) { Remove-Item -LiteralPath $previousCLI -Force -ErrorAction SilentlyContinue }
    }
}

if ($ProfileOnly) {
    Invoke-InstallerStep 'PowerShell profile setup' 'Check profile file permissions and available disk space.' { Update-PowerShellProfile }
    return
}

if ($SetupPathOnly) {
    Invoke-InstallerStep 'Go toolchain setup' 'Check the reported download URL, Go version, permissions and available disk space.' { Ensure-Go }
    Invoke-InstallerStep 'Shell PATH and profile setup' 'Check user PATH registry access and PowerShell profile permissions.' { Setup-Shell }
    return
}

if ($CloakBrowserOnly) {
    Invoke-InstallerStep 'CloakBrowser setup' 'Check Node/npm, the reported server error, connection, proxy and cache directory permissions.' { Install-CloakBrowser }
    Invoke-InstallerStep 'Runtime configuration' 'Correct the reported port or JSON error; check configuration directory permissions.' { Configure-RuntimeDefaults }
    return
}

$completed = $false
try {
    if (Test-InstallerUi) {
        $null = Start-ReleaseDownload 6>&1
        $script:Ui = Start-InstallerUi 'Solomon installer' $Version @('Go', 'GNU Make', 'Shell PATH', 'CloakBrowser', 'Runtime configuration', 'Solomon')
    }
    else { Start-ReleaseDownload }
    Invoke-InstallerStep 'Go toolchain setup' 'Check the reported download URL, Go version, permissions and available disk space.' { Ensure-Go } 'Go'
    Invoke-InstallerStep 'GNU Make setup' 'Check the winget error, App Installer availability and the refreshed PATH.' { Ensure-Make } 'GNU Make'
    Invoke-InstallerStep 'Shell PATH and profile setup' 'Check user PATH registry access and PowerShell profile permissions.' { Setup-Shell } 'Shell PATH'
    Invoke-InstallerStep 'CloakBrowser setup' 'Check Node/npm, the reported server error, connection, proxy and cache directory permissions.' { Install-CloakBrowser } 'CloakBrowser'
    Invoke-InstallerStep 'Runtime configuration' 'Correct the reported port or JSON error; check configuration directory permissions.' { Configure-RuntimeDefaults }
    Invoke-InstallerStep 'Solomon CLI and desktop setup' 'Check the reported release URL, checksum, running-process or desktop setup error. Use solomon upgrade if Solomon is running.' { Install-Solomon } 'Solomon'
    $completed = $true
}
finally {
    Stop-BackgroundDownload $script:ReleaseDownload
    $presented = [bool]$script:Ui
    Stop-InstallerUi -Succeeded:$completed
}
if (-not $presented) { Write-Host 'Done.' }
