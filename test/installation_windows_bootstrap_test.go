package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func installerPowerShell(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"powershell", "pwsh"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Skip("PowerShell unavailable")
	return ""
}

func runWindowsInstallerFixture(t *testing.T, body string, args ...string) {
	t.Helper()
	fixture := filepath.Join(t.TempDir(), "check.ps1")
	if err := os.WriteFile(fixture, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	commandArgs := []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", fixture, filepath.Join(repoRoot(t), "scripts", "install.ps1"), t.TempDir()}
	command := exec.Command(installerPowerShell(t), append(commandArgs, args...)...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Windows installer regression: %v\n%s", err, output)
	}
}

const windowsInstallerFixtureFunctions = `
$ErrorActionPreference = 'Stop'
$tokens = $null; $errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($Installer, [ref]$tokens, [ref]$errors)
if ($errors.Count) { throw ($errors | Out-String) }
foreach ($name in @('Ensure-Make', 'Find-MakeExecutable', 'Update-InstallerProcessPath')) {
 $definition = $ast.Find({param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq $name}, $true)
 if (-not $definition) { throw "Missing function $name" }
 # Stub only the registry boundary; never modify the host user/machine PATH.
 $text = $definition.Extent.Text.Replace("[Environment]::GetEnvironmentVariable('Path', 'User')", '$script:fixtureUserPath').Replace("[Environment]::GetEnvironmentVariable('Path', 'Machine')", '$script:fixtureMachinePath')
 Invoke-Expression $text
}
`

func TestWindowsInstallerMakeAvailableInCurrentProcess(t *testing.T) {
	for _, scenario := range []string{"existing", "stale user PATH", "stale machine PATH", "installed user PATH", "installed machine PATH", "winget links", "winget package", "elevated machine package", "missing winget", "winget failure", "missing make after install", "broken existing make", "broken installed make"} {
		t.Run(scenario, func(t *testing.T) {
			runWindowsInstallerFixture(t, `param($Installer, $Fixture, $Scenario)
`+windowsInstallerFixtureFunctions+`
$script:fixtureUserPath = ''; $script:fixtureMachinePath = ''
$env:LOCALAPPDATA = Join-Path $Fixture 'local app data'
$env:ProgramFiles = Join-Path $Fixture 'Program Files'
$sessionDir = Join-Path $Fixture 'session-only Go'
$makeDir = Join-Path $Fixture 'GNU Make with spaces'
$links = Join-Path $env:LOCALAPPDATA 'Microsoft/WinGet/Links'
$env:Path = $sessionDir
$script:wingetCalls = 0; $script:makeCalls = 0; $script:persisted = @()
$script:availableDir = $makeDir
$packageBin = Join-Path $env:LOCALAPPDATA 'Microsoft/WinGet/Packages/ezwinports.make_fixture/make/bin'
$definition = $ast.Find({param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq 'Ensure-Make'}, $true)
Invoke-Expression ($definition.Extent.Text.Replace('& $makePath --version', 'Invoke-FixtureMake $makePath --version'))
if ($Scenario -eq 'existing' -or $Scenario -eq 'broken existing make') { $env:Path += ";$makeDir" }
if ($Scenario -eq 'stale user PATH') { $script:fixtureUserPath = $makeDir }
if ($Scenario -eq 'stale machine PATH') { $script:fixtureMachinePath = $makeDir }
function Get-Command {
 param($Name, $CommandType, $ErrorAction)
 if ($Name -eq 'winget') {
  if ($Scenario -ne 'missing winget') { return [pscustomobject]@{Source='winget.exe'} }
  return $null
 }
 if ($Name -ne 'make') { throw "Unexpected command lookup $Name" }
 if (($env:Path -split ';') -contains $script:availableDir) { return [pscustomobject]@{Source=(Join-Path $script:availableDir 'make.exe')} }
 return $null
}
function Invoke-FixtureMake {
 param($Executable)
 $expected = [IO.Path]::GetFullPath((Join-Path $script:availableDir 'make.exe'))
 if ([IO.Path]::GetFullPath($Executable) -ne $expected) { throw "Expected $expected, got $Executable" }
 if (($args -join ' ') -ne '--version') { throw 'Expected make --version' }
 $script:makeCalls++
 $global:LASTEXITCODE = if ($Scenario -like 'broken *') { 1 } else { 0 }
 'GNU Make 4.4.1'
}
function Get-WinGetMakeScope {
 if ($Scenario -eq 'elevated machine package') { return 'machine' }
 return 'user'
}
function winget {
 $script:wingetCalls++
 $scope = if ($Scenario -eq 'elevated machine package') { 'machine' } else { 'user' }
 if (($args -join ' ') -ne "install --id ezwinports.make -e --scope $scope --accept-source-agreements --accept-package-agreements") { throw "Unexpected winget arguments: $args" }
 $global:LASTEXITCODE = 0
 switch ($Scenario) {
  'winget failure' { $global:LASTEXITCODE = 23 }
  'elevated machine package' {
   $script:availableDir = Join-Path $env:ProgramFiles 'WinGet/Packages/ezwinports.make_fixture/bin'
   New-Item -ItemType Directory -Force -Path $script:availableDir | Out-Null
   New-Item -ItemType File -Path (Join-Path $script:availableDir 'make.exe') | Out-Null
  }
  'installed user PATH' { $script:fixtureUserPath = $makeDir }
  'installed machine PATH' { $script:fixtureMachinePath = $makeDir }
  'winget links' {
   New-Item -ItemType Directory -Force -Path $links | Out-Null
   $script:availableDir = $links
  }
  'winget package' {
   New-Item -ItemType Directory -Force -Path $packageBin | Out-Null
   New-Item -ItemType File -Path (Join-Path $packageBin 'make.exe') | Out-Null
   $script:availableDir = $packageBin
  }
  'broken installed make' { $script:fixtureUserPath = $makeDir }
 }
}
function Add-UserPathEntry { param($Entry) $script:persisted += $Entry }
$expectedFailure = switch ($Scenario) {
 'missing winget' { 'winget not found*' }
 'winget failure' { '*winget failed (exit code 23)*' }
 'missing make after install' { '*make.exe is unavailable*' }
 'broken existing make' { '*cannot run*' }
 'broken installed make' { '*cannot run*' }
 default { '' }
}
$caught = $false
try { Ensure-Make }
catch {
 $caught = $true
 if (-not $expectedFailure -or $_.Exception.Message -notlike $expectedFailure) { throw }
}
if ($expectedFailure -and -not $caught) { throw 'Expected failure was accepted' }
$expectedWinget = if ($Scenario -in @('existing', 'stale user PATH', 'stale machine PATH', 'broken existing make', 'missing winget')) { 0 } else { 1 }
if ($script:wingetCalls -ne $expectedWinget) { throw "Unexpected install attempts: $script:wingetCalls" }
if (-not (($env:Path -split ';') -contains $sessionDir)) { throw 'Session-only Go PATH was lost' }
if (-not $expectedFailure -and $script:makeCalls -ne 1) { throw 'make was not verified' }
if ($Scenario -eq 'winget links' -and $script:persisted -notcontains $links) { throw 'WinGet Links was not persisted' }
`, scenario)
		})
	}
}

func TestWindowsInstallerPathRefreshPreservesAndDeduplicatesEntries(t *testing.T) {
	runWindowsInstallerFixture(t, `param($Installer, $Fixture)
`+windowsInstallerFixtureFunctions+`
$env:SOLOMON_PATH_FIXTURE = Join-Path $Fixture 'expanded directory'
$env:Path = 'C:\session Go;C:\Shared\; ;C:\case'
$script:fixtureUserPath = 'c:\SHARED;%SOLOMON_PATH_FIXTURE%;C:\user'
$script:fixtureMachinePath = 'C:\CASE\;C:\machine'
Update-InstallerProcessPath
$expected = "C:\session Go;C:\Shared\;C:\case;$env:SOLOMON_PATH_FIXTURE;C:\user;C:\machine"
if ($env:Path -cne $expected) { throw "Unexpected refreshed PATH: $env:Path" }
Update-InstallerProcessPath
if ($env:Path -cne $expected) { throw 'PATH refresh is not idempotent' }
$env:Path = ''; $script:fixtureUserPath = ''; $script:fixtureMachinePath = ''
Update-InstallerProcessPath
if ($env:Path) { throw 'Empty PATH produced bogus entries' }
`)
}

func TestWindowsInstallerExecutionPolicyIsProcessOnly(t *testing.T) {
	for _, name := range []string{"README.md", "docs/user-guide/installation.md"} {
		data, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
		if !strings.Contains(normalized, "```powershell\nirm https://raw.githubusercontent.com/SAPPHIR3-ROS3/Solomon/main/scripts/install.ps1 | iex\n```") {
			t.Fatalf("%s: expected a single online installation command", name)
		}
	}
	runWindowsInstallerFixture(t, `param($Installer, $Fixture)
$ErrorActionPreference = 'Stop'
$tokens = $null; $errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($Installer, [ref]$tokens, [ref]$errors)
if ($errors.Count) { throw ($errors | Out-String) }
$policyCommands = @($ast.FindAll({param($node) $node -is [System.Management.Automation.Language.CommandAst] -and $node.GetCommandName() -eq 'Set-ExecutionPolicy'}, $true))
if ($policyCommands.Count -ne 1) { throw 'Expected exactly one policy command' }
$script:policyCalls = 0
function Set-ExecutionPolicy {
 param($Scope, $ExecutionPolicy, [switch]$Force, $ErrorAction)
 if ($Scope -ne 'Process' -or $ExecutionPolicy -ne 'Bypass' -or -not $Force -or $ErrorAction -ne 'Stop') { throw 'Policy bypass must be process-only and failures must stop installation' }
 $script:policyCalls++
}
Invoke-Expression $policyCommands[0].Extent.Text
if ($script:policyCalls -ne 1) { throw 'Bypass was not invoked' }
# With Restricted, execute the online bootstrap (iex is permitted) in this isolated
# test process and verify the real policy changes only at Process scope on Windows.
Remove-Item Function:Set-ExecutionPolicy
if ([Environment]::OSVersion.Platform -eq [PlatformID]::Win32NT) {
 # Run startup before querying policy: inherited PowerShell 7 module paths can
 # otherwise break Windows PowerShell's own Security module in this fixture.
 $bootstrap = @($ast.EndBlock.Statements | Where-Object { $_ -isnot [System.Management.Automation.Language.FunctionDefinitionAst] -and $_.Extent.StartOffset -lt $policyCommands[0].Extent.StartOffset })
 foreach ($statement in $bootstrap) { Invoke-Expression $statement.Extent.Text }
 if ($PSVersionTable.PSEdition -eq 'Desktop' -and ($env:PSModulePath -split ';')[0] -ne (Join-Path $PSHOME 'Modules')) { throw 'Host modules must precede inherited modules' }
 $user = Get-ExecutionPolicy -Scope CurrentUser
 $machine = Get-ExecutionPolicy -Scope LocalMachine
 Set-ExecutionPolicy -Scope Process -ExecutionPolicy Restricted -Force
 foreach ($statement in $bootstrap) { Invoke-Expression $statement.Extent.Text }
 if ((Get-ExecutionPolicy -Scope Process) -ne 'Bypass') { throw 'Restricted process was not bypassed' }
 if ((Get-ExecutionPolicy -Scope CurrentUser) -ne $user -or (Get-ExecutionPolicy -Scope LocalMachine) -ne $machine) { throw 'Persistent policy changed' }
}
`)
}

func TestWindowsInstallerBrowserDownloadRecovery(t *testing.T) {
	for _, scenario := range []string{"success", "retry", "exhausted", "npm failure", "changed wrapper", "longer timeout", "no previous cache"} {
		t.Run(scenario, func(t *testing.T) {
			runWindowsInstallerFixture(t, `param($Installer, $Fixture, $Scenario)
$ErrorActionPreference = 'Stop'
$tokens = $null; $errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($Installer, [ref]$tokens, [ref]$errors)
if ($errors.Count) { throw ($errors | Out-String) }
foreach ($name in @('Invoke-InstallerCommand', 'Set-CloakBrowserDownloadTimeout', 'Install-CloakBrowser')) {
 $definition = $ast.Find({param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq $name}, $true)
 Invoke-Expression $definition.Extent.Text
}
$env:SOLOMON_HOME = Join-Path $Fixture 'home with spaces'
$cloak = Join-Path $env:SOLOMON_HOME 'cloakbrowser'
$download = Join-Path $cloak 'node_modules/cloakbrowser/dist/download.js'
New-Item -ItemType Directory -Force -Path (Split-Path $download -Parent) | Out-Null
$constant = 'const DOWNLOAD_TIMEOUT_MS = 600_000; // 10 minutes'
if ($Scenario -eq 'changed wrapper') { $constant = 'const NEW_TIMEOUT = 600_000;' }
if ($Scenario -eq 'longer timeout') { $constant = 'const DOWNLOAD_TIMEOUT_MS = 7200000;' }
$verification = 'export const verifyDownloadChecksum = () => true;'
[IO.File]::WriteAllText($download, $constant + [Environment]::NewLine + $verification)
function Test-CloakBrowserReady { $false }
function Ensure-Node {}
$script:attempts = 0; $script:sleeps = 0
function npm {
 $global:LASTEXITCODE = 0
 if ($Scenario -eq 'npm failure') { $global:LASTEXITCODE = 1 }
}
function npx {
 $script:attempts++
 if ($env:CLOAKBROWSER_CACHE_DIR -ne (Join-Path $cloak 'cache')) { throw 'Download used wrong cache' }
 $global:LASTEXITCODE = 0
 if ($Scenario -eq 'exhausted' -or ($Scenario -eq 'retry' -and $script:attempts -eq 1)) { $global:LASTEXITCODE = 1 }
}
function Start-Sleep { param($Seconds); if ($Seconds -ne 5) { throw 'Wrong retry delay' }; $script:sleeps++ }
$env:CLOAKBROWSER_CACHE_DIR = 'previous-cache'
if ($Scenario -eq 'no previous cache') { Remove-Item Env:CLOAKBROWSER_CACHE_DIR }
$before = (Get-Location).Path
$failure = $null
try { Install-CloakBrowser } catch { $failure = $_.Exception.Message }
if ((Get-Location).Path -ne $before) { throw 'Installer did not restore working directory' }
if ($Scenario -eq 'no previous cache') {
 if (Test-Path Env:CLOAKBROWSER_CACHE_DIR) { throw 'Installer leaked cache override' }
} elseif ($env:CLOAKBROWSER_CACHE_DIR -ne 'previous-cache') { throw 'Installer did not restore cache override' }
$expectedAttempts = 1; $expectedSleeps = 0
switch ($Scenario) {
 'retry' { $expectedAttempts = 2; $expectedSleeps = 1 }
 'exhausted' { $expectedAttempts = 3; $expectedSleeps = 2; if ($failure -notlike '*failed after 3 attempts*') { throw 'Missing actionable download failure' } }
 'npm failure' { $expectedAttempts = 0; if ($failure -notlike '*npm install cloakbrowser failed*') { throw 'npm failure was ignored' } }
 'changed wrapper' { $expectedAttempts = 0; if ($failure -notlike '*timeout format changed*') { throw 'Changed wrapper was silently accepted' } }
 default { if ($failure) { throw $failure } }
}
if ($Scenario -eq 'retry' -and $failure) { throw $failure }
if ($script:attempts -ne $expectedAttempts -or $script:sleeps -ne $expectedSleeps) { throw 'Unexpected download attempts or delays' }
if ($Scenario -notin @('npm failure', 'changed wrapper')) {
 $source = [IO.File]::ReadAllText($download)
 $expected = 'const DOWNLOAD_TIMEOUT_MS = 3600000;'
 if ($Scenario -eq 'longer timeout') { $expected = 'const DOWNLOAD_TIMEOUT_MS = 7200000;' }
 if (-not $source.Contains($expected) -or -not $source.Contains($verification)) { throw 'Timeout not extended safely' }
 Set-CloakBrowserDownloadTimeout $cloak
 if ([IO.File]::ReadAllText($download) -ne $source) { throw 'Timeout adaptation is not idempotent' }
}
`, scenario)
		})
	}
}

func TestWindowsInstallerMakeRealCommandDiscovery(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Real command discovery requires Windows")
	}
	runWindowsInstallerFixture(t, `param($Installer, $Fixture)
`+windowsInstallerFixtureFunctions+`
$script:fixtureUserPath = ''; $script:fixtureMachinePath = ''
$env:LOCALAPPDATA = Join-Path $Fixture 'local app data'
$env:Path = Join-Path $Fixture 'session Go'
$links = Join-Path $env:LOCALAPPDATA 'Microsoft/WinGet/Links'
function Add-UserPathEntry { param($Entry) }
function Get-WinGetMakeScope { 'user' }
function winget {
 New-Item -ItemType Directory -Force -Path $links | Out-Null
 [IO.File]::WriteAllText((Join-Path $links 'make.cmd'), ('@echo off' + [Environment]::NewLine + 'if "%1"=="--version" (echo GNU Make 4.4.1 & exit /b 0)' + [Environment]::NewLine + 'exit /b 9' + [Environment]::NewLine))
 $global:LASTEXITCODE = 0
}
Ensure-Make
if (-not (Get-Command make -ErrorAction Stop)) { throw 'Real make command discovery failed' }
`)
}
