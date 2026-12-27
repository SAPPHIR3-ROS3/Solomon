#Requires -Version 5.1
$ErrorActionPreference = 'Stop'

if (-not $env:RELEASE_TAG) { throw 'RELEASE_TAG is required' }
if (-not $env:GITHUB_REPOSITORY) { throw 'GITHUB_REPOSITORY is required' }

$repo = $env:GITHUB_REPOSITORY
$legacyTag = if ($env:UPGRADE_SMOKE_LEGACY_TAG) { $env:UPGRADE_SMOKE_LEGACY_TAG } else { 'v2026.624.0' }
$fixedBaseline = if ($env:UPGRADE_SMOKE_FIXED_BASELINE) { $env:UPGRADE_SMOKE_FIXED_BASELINE } else { 'v2026.701.0' }
$smokeRoot = if ($env:UPGRADE_SMOKE_ROOT) { $env:UPGRADE_SMOKE_ROOT } else { Join-Path $env:TEMP ("solomon-upgrade-smoke-" + [guid]::NewGuid().ToString('N')) }
$strictErrorPatterns = @(
    'InvalidOperation',
    'RestartExe',
    'Cannot create a file when that file already exists'
)

function Get-PrevRelease {
    $headers = @{ 'User-Agent' = 'solomon-upgrade-smoke' }
    if ($env:GH_TOKEN) {
        $headers['Authorization'] = "Bearer $($env:GH_TOKEN)"
    }
    for ($attempt = 1; $attempt -le 5; $attempt++) {
        try {
            $allReleases = Invoke-RestMethod -Uri "https://api.github.com/repos/$repo/releases?per_page=100" -Headers $headers
            $releases = @($allReleases | Where-Object { $_.prerelease -ne $true -and $_.draft -ne $true })
            if ($releases.Count -ge 2) {
                return [string]$releases[1].tag_name
            }
        } catch {
            if ($attempt -ge 5) { throw }
            Write-Host "release lookup failed (attempt $attempt/5); retrying..."
            Start-Sleep -Seconds 2
        }
    }
    return ''
}

function Test-ReleaseExists {
    param([string]$Tag)
    try {
        Invoke-WebRequest -Uri "https://github.com/$repo/releases/tag/$Tag" -Method Head -UseBasicParsing | Out-Null
        return $true
    } catch {
        return $false
    }
}

function Test-VersionGe {
    param([string]$Left, [string]$Right)
    return ($Left.TrimStart('v') -ge $Right.TrimStart('v'))
}

function Test-HasCliMarker {
    param([string]$Exe)
    $bytes = [System.IO.File]::ReadAllBytes($Exe)
    $text = [System.Text.Encoding]::ASCII.GetString($bytes)
    return $text -match 'solomon-cli-upgrade-v1'
}

function Assert-LogStrict {
    param([string]$LogPath, [string]$FromTag)
    if (-not (Test-VersionGe $FromTag $fixedBaseline)) {
        return
    }
    if (-not (Test-Path $LogPath)) {
        throw "missing upgrade log: $LogPath"
    }
    $content = Get-Content -Path $LogPath -Raw
    foreach ($pattern in $strictErrorPatterns) {
        if ($content -match [regex]::Escape($pattern)) {
            throw "upgrade smoke: forbidden output for ${FromTag}: ${pattern}`n$content"
        }
    }
}

function Get-CaseDir {
    param([string]$FromTag)
    $safe = $FromTag -replace '[^A-Za-z0-9._-]', '_'
    return Join-Path $smokeRoot "$safe-cli"
}

function Get-DefaultBinDir {
    $gobin = (go env GOBIN).Trim()
    if ($gobin) {
        return $gobin
    }
    return Join-Path (go env GOPATH) 'bin'
}

function Install-Release {
    param([string]$FromTag)
    Remove-Item Env:GOBIN -ErrorAction SilentlyContinue
    $binDir = Get-DefaultBinDir
    if (-not (Test-PathHasDir $binDir)) {
        $env:Path = "$binDir;" + $env:Path
    }
    for ($attempt = 1; ; $attempt++) {
        try {
            $script = irm "https://raw.githubusercontent.com/$repo/main/scripts/install.ps1"
            break
        } catch {
            if ($attempt -ge 5) { throw }
            Start-Sleep -Seconds 5
        }
    }
    $block = [scriptblock]::Create($script)
    & $block -Version $FromTag
}

function Test-PathHasDir {
    param([string]$Dir)
    $Dir = $Dir.Trim().TrimEnd('\')
    foreach ($part in ($env:Path -split ';')) {
        if ($part -and $part.Trim().TrimEnd('\') -ieq $Dir) {
            return $true
        }
    }
    return $false
}

function Get-ExePath {
    return Join-Path (Get-DefaultBinDir) 'solomon.exe'
}

function Write-UpgradeLog {
    param([string]$LogPath)
    if (-not $LogPath) { return }
    foreach ($path in @($LogPath, "${LogPath}.err")) {
        if (-not (Test-Path $path)) {
            continue
        }
        Write-Host "---- upgrade log ($path) ----"
        Get-Content -Path $path -Raw
        Write-Host '---- end upgrade log ----'
    }
}

function Test-ReleaseVersionOutput {
    param([string]$Output, [string]$Expected)
    $plain = $Output -replace '\x1B\[[0-?]*[ -/]*[@-~]', ''
    return @($plain -split '\r?\n' | Where-Object { $_.Trim() -ceq $Expected }).Count -gt 0
}

function Get-SmokeInstallationProcesses {
    param([string]$Exe, [switch]$CoordinatorsOnly)
    $homeDir = if ($env:SOLOMON_HOME) { $env:SOLOMON_HOME } else { Join-Path $env:USERPROFILE '.solomon' }
    $coordinatorDir = Join-Path $homeDir 'logs/update'
    $desktop = Join-Path ([System.IO.Path]::GetDirectoryName($Exe)) 'solomon-desktop.exe'
    return @(Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object {
        $path = [string]$_.ExecutablePath
        $coordinator = $path -and
            ([System.IO.Path]::GetDirectoryName($path) -ieq $coordinatorDir) -and
            ([System.IO.Path]::GetFileName($path) -like 'coordinator-*.exe')
        $coordinator -or (-not $CoordinatorsOnly -and ($path -ieq $Exe -or $path -ieq $desktop))
    })
}

function Wait-UpgradeCoordinators {
    param([string]$Exe, [int]$MaxAttempts = 60)
    for ($attempt = 1; $attempt -le $MaxAttempts; $attempt++) {
        $running = @(Get-SmokeInstallationProcesses $Exe -CoordinatorsOnly)
        if ($running.Count -eq 0) { return }
        Start-Sleep -Milliseconds 500
    }
    throw "Upgrade coordinator did not finish: $($running.ProcessId -join ', ')"
}

function Stop-SmokeInstallation {
    param([string]$Exe, [int]$MaxAttempts = 60)
    Wait-UpgradeCoordinators $Exe $MaxAttempts
    for ($attempt = 1; $attempt -le $MaxAttempts; $attempt++) {
        & $Exe server stop
        if ($LASTEXITCODE -ne 0) { throw "Cannot stop smoke daemon (exit code $LASTEXITCODE)" }
        $running = @(Get-SmokeInstallationProcesses $Exe)
        if ($running.Count -eq 0) { return }
        Start-Sleep -Milliseconds 500
    }
    throw "Previous smoke installation is still running: $($running.ProcessId -join ', ')"
}

function Wait-TargetVersion {
    param([string]$Exe, [string]$LogPath = '', [int]$MaxAttempts = 90)
    $last = ''
    $binaryVersion = ''
    for ($attempt = 1; $attempt -le $MaxAttempts; $attempt++) {
        $binaryVersion = (& $Exe version --binary 2>&1 | Out-String).Trim()
        $binaryExit = $LASTEXITCODE
        $ver = (& $Exe version 2>&1 | Out-String).Trim()
        $last = $ver
        if ($binaryExit -eq 0 -and $LASTEXITCODE -eq 0 -and
            (Test-ReleaseVersionOutput $binaryVersion $env:RELEASE_TAG) -and
            (Test-ReleaseVersionOutput $ver $env:RELEASE_TAG)) {
            Write-Host "Upgrade smoke OK ($($env:RELEASE_TAG)): $ver"
            return
        }
        Start-Sleep -Seconds 2
    }
    Write-UpgradeLog $LogPath
    throw "Upgrade smoke failed: expected $($env:RELEASE_TAG), binary=$binaryVersion, daemon=$last"
}

function Invoke-CliUpgrade {
    param([string]$Exe, [string]$LogPath)
    # The runner's job forbids CREATE_BREAKAWAY_FROM_JOB used by old updaters.
    # WMI starts the CLI outside that job, while preserving the runner user's env.
    # https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects
    $launchScript = "${LogPath}.launch.ps1"
    $quotedExe = $Exe.Replace("'", "''")
    $quotedLog = $LogPath.Replace("'", "''")
    @"
& '$quotedExe' upgrade > '$quotedLog' 2> '${quotedLog}.err'
exit `$LASTEXITCODE
"@ | Set-Content -LiteralPath $launchScript -Encoding utf8
    $shellExe = (Get-Process -Id $PID).Path
    $startup = New-CimInstance -ClassName Win32_ProcessStartup -ClientOnly -Property @{
        CreateFlags = [uint32]0x01000400 # Break away from the WMI job; Unicode env.
        EnvironmentVariables = [string[]]@(
            [Environment]::GetEnvironmentVariables().GetEnumerator() |
                ForEach-Object { "$($_.Key)=$($_.Value)" }
        )
    }
    $result = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{
        CommandLine = ('"{0}" -NoProfile -ExecutionPolicy Bypass -File "{1}"' -f $shellExe, $launchScript)
        CurrentDirectory = (Get-Location).ProviderPath
        ProcessStartupInformation = $startup
    }
    if ($result.ReturnValue -ne 0) {
        throw "Cannot start upgrade smoke outside runner job: WMI status $($result.ReturnValue)"
    }
    $p = Get-Process -Id $result.ProcessId -ErrorAction SilentlyContinue
    try {
        Wait-TargetVersion $Exe $LogPath
    } catch {
        $content = @($LogPath, "${LogPath}.err") |
            Where-Object { Test-Path $_ } |
            ForEach-Object { Get-Content -Path $_ -Raw }
        if ($env:GH_TOKEN -and $content) {
            $content = $content -join "`n"
            if ($content -match '403 Forbidden') {
                Write-Host "solomon upgrade hit GitHub API limits; retrying with install.ps1 ($($env:RELEASE_TAG))"
                Install-Release $env:RELEASE_TAG
                Wait-TargetVersion $Exe $LogPath
            } else {
                throw
            }
        } else {
            throw
        }
    }
    if ($p -and -not $p.WaitForExit(30000)) {
        throw 'Upgrade CLI did not exit after the target runtime became ready'
    }
    Wait-UpgradeCoordinators $Exe
    Remove-Item -LiteralPath $launchScript -ErrorAction SilentlyContinue
    if (Test-Path "${LogPath}.err") {
        $stderr = Get-Content -Path "${LogPath}.err" -Raw
        if ($stderr) { Add-Content -Path $LogPath -Value $stderr }
    }
}

function Invoke-UpgradeSmokeCase {
    param([string]$FromTag)

    $logPath = "$(Get-CaseDir $FromTag).log"
    Write-Host "Upgrade smoke (cli): $FromTag -> $($env:RELEASE_TAG)"
    $installedExe = Get-ExePath
    if (Test-Path -LiteralPath $installedExe) {
        Stop-SmokeInstallation $installedExe
    }
    Install-Release $FromTag
    $exe = Get-ExePath
    $env:NO_COLOR = '1'

    $current = (& $exe version --binary 2>&1 | Out-String).Trim()
    Write-Host "Installed source release: $current"
    if ($current -notlike "*$FromTag*") {
        throw "expected version to include $FromTag, got $current"
    }

    if (-not (Test-HasCliMarker $exe)) {
        Write-Host "Skipping CLI upgrade smoke for ${FromTag}: no solomon upgrade CLI"
        return
    }
    Invoke-CliUpgrade $exe $logPath
    Assert-LogStrict $logPath $FromTag
}

$prev = Get-PrevRelease
$sources = @()
if ($prev -and $prev -ne $env:RELEASE_TAG) {
    $sources += $prev
}
if ($legacyTag -ne $env:RELEASE_TAG -and $legacyTag -ne $prev -and (Test-ReleaseExists $legacyTag)) {
    $sources += $legacyTag
}
if ($sources.Count -eq 0) {
    Write-Host 'Skipping upgrade smoke: no source tags to test'
    exit 0
}

New-Item -ItemType Directory -Force -Path $smokeRoot | Out-Null
foreach ($fromTag in $sources) {
    if ($fromTag -eq $env:RELEASE_TAG) { continue }
    Invoke-UpgradeSmokeCase $fromTag
}
