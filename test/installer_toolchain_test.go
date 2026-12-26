package test

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestUnixInstallerChecksLocalGoInsteadOfAutoDownloadedToolchain(t *testing.T) {
	for _, scenario := range []string{"older", "current", "forced"} {
		t.Run(scenario, func(t *testing.T) {
			command := exec.Command(installerBash(t), "-c", `
source "$1"
fixture_dir="$(cd "$2" && pwd)"; scenario="$3"
fixture_version=1.25.0; fixture_installs=0
[[ "$scenario" != current ]] || fixture_version="$GO_REQUIRED"
export GOTOOLCHAIN=auto
[[ "$scenario" != forced ]] || export GOTOOLCHAIN=go1.27.3
previous_toolchain="$GOTOOLCHAIN"
go() {
  case "$*" in
    version)
      if [[ "$GOTOOLCHAIN" == local ]]; then echo "go version go$fixture_version linux/amd64"
      else echo 'go version go1.99.0 linux/amd64'; fi ;;
    'env GOBIN') echo "$fixture_dir/bin" ;;
    *) echo "Unexpected go command: $*" >&2; return 95 ;;
  esac
}
install_go() { fixture_installs=$((fixture_installs + 1)); fixture_version="$GO_REQUIRED"; }
ensure_go
expected=1; [[ "$scenario" != current ]] || expected=0
[[ "$fixture_installs" == "$expected" ]]
[[ "$(go_semver)" == "$GO_REQUIRED" ]]
[[ "$GOTOOLCHAIN" == "$previous_toolchain" ]]
`, "installer-test", filepath.ToSlash(installerScriptFixture(t)), filepath.ToSlash(t.TempDir()), scenario)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("toolchain migration: %v\n%s", err, output)
			}
		})
	}
}

func TestPowerShellInstallerRestoresToolchainEnvironment(t *testing.T) {
	runWindowsInstallerFixture(t, `param($Installer, $Fixture)
$ErrorActionPreference = 'Stop'
$tokens = $null; $errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($Installer, [ref]$tokens, [ref]$errors)
if ($errors.Count) { throw ($errors | Out-String) }
$definition = $ast.Find({param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq 'Get-GoSemVer'}, $true)
Invoke-Expression $definition.Extent.Text
function go {
 if ($env:GOTOOLCHAIN -ne 'local') { throw 'Automatic toolchain lookup was not disabled' }
 $global:LASTEXITCODE = 0
 if ($script:failure) { $global:LASTEXITCODE = 42 }
 'go version go1.25.0 windows/amd64'
}
foreach ($value in @($null, 'auto', 'go1.27.3')) {
 $env:GOTOOLCHAIN = $value
 $version = Get-GoSemVer
 if ($version -ne '1.25.0' -or $env:GOTOOLCHAIN -ne $value) { throw 'Incorrect toolchain version or leaked environment' }
 $script:failure = $true
 try { Get-GoSemVer; throw 'Accepted failed go command' } catch { if ($_ -notmatch 'go version failed') { throw } }
 if ($env:GOTOOLCHAIN -ne $value) { throw 'Toolchain environment not restored after failure' }
 $script:failure = $false
}
`)
}

func TestUnixInstallerReusesVerifiedGoArchive(t *testing.T) {
	for _, scenario := range []string{"cached", "corrupt", "missing"} {
		t.Run(scenario, func(t *testing.T) {
			command := exec.Command(installerBash(t), "-c", `
source "$1"
export HOME="$(cd "$2" && pwd)"
export TMPDIR="$HOME/tmp"
GO_INSTALL_ROOT="$HOME/tools/go"
mkdir -p "$HOME/Downloads" "$TMPDIR" "$HOME/build/go/bin"
cd "$HOME"
printf '#!/bin/sh\necho "go version go1.27.3 linux/amd64"\n' > build/go/bin/go
chmod +x build/go/bin/go
tar -czf fixture.tar.gz -C build go
archive="$HOME/Downloads/go1.27.3.linux-amd64.tar.gz"
case "$3" in
  cached) cp fixture.tar.gz "$archive" ;;
  corrupt) printf 'invalid archive' > "$archive" ;;
esac
detect_platform() { echo linux-amd64; }
xdg-user-dir() { echo "$HOME/Downloads"; }
file_sha256() {
  if cmp -s "$1" fixture.tar.gz; then
    echo 65efbc80fdc1fa2cd2631cad5b481777a68e8725f34e89f50fc6ac714e379b40
  else
    echo mismatch
  fi
}
curl() {
  printf '%s\n' "$2" > "$HOME/downloaded"
  cp fixture.tar.gz "$4"
}
install_go
[[ "$("$GO_INSTALL_ROOT/bin/go" version)" == 'go version go1.27.3 linux/amd64' ]]
case "$3" in
  cached) [[ ! -e downloaded ]] && cmp -s "$archive" fixture.tar.gz ;;
  corrupt) [[ -s downloaded && "$(cat "$archive")" == 'invalid archive' ]] ;;
  missing) [[ -s downloaded ]] ;;
esac
`, "installer-test", filepath.ToSlash(installerScriptFixture(t)), filepath.ToSlash(t.TempDir()), scenario)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("Go archive reuse: %v\n%s", err, output)
			}
		})
	}
}

func TestPowerShellInstallerExtractsOnlyRequiredGoFiles(t *testing.T) {
	runWindowsInstallerFixture(t, `param($Installer, $Fixture)
$ErrorActionPreference = 'Stop'
$tokens = $null; $errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($Installer, [ref]$tokens, [ref]$errors)
if ($errors.Count) { throw ($errors | Out-String) }
$definition = $ast.Find({param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq 'Expand-GoArchive'}, $true)
Invoke-Expression $definition.Extent.Text
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
function New-FixtureArchive($Path, $Names) {
 $zip = [IO.Compression.ZipFile]::Open($Path, [IO.Compression.ZipArchiveMode]::Create)
 try {
  foreach ($name in $Names) {
   $writer = New-Object IO.StreamWriter ($zip.CreateEntry($name).Open())
   try { $writer.Write($name) } finally { $writer.Dispose() }
  }
 } finally { $zip.Dispose() }
}
$work = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString('n'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
 $kept = @('go/VERSION', 'go/bin/go.exe', 'go/src/go/doc/doc.go', 'go/src/testing/testing.go')
 $skipped = @('go/test/run.go', 'go/api/go1.txt', 'go/doc/spec.html', 'go/src/fmt/fmt_test.go', 'go/src/fmt/testdata/input.txt')
 $archive = Join-Path $work 'go.zip'
 New-FixtureArchive $archive ($kept + $skipped)
 $output = Join-Path $work 'output'
 Expand-GoArchive -Archive $archive -Destination $output
 foreach ($name in $kept) {
  if ([IO.File]::ReadAllText((Join-Path $output $name)) -ne $name) { throw "Missing or invalid $name" }
 }
 foreach ($name in $skipped) {
  if (Test-Path -LiteralPath (Join-Path $output $name)) { throw "Unexpected $name" }
 }
 $unsafe = Join-Path $work 'unsafe.zip'
 New-FixtureArchive $unsafe @('../escaped.txt')
 $rejected = $false
 try { Expand-GoArchive -Archive $unsafe -Destination $output } catch { $rejected = $_ -match 'Unsafe path' }
 if (-not $rejected -or (Test-Path -LiteralPath (Join-Path $work 'escaped.txt'))) { throw 'Accepted an unsafe path' }
} finally { Remove-Item -LiteralPath $work -Recurse -Force }
`)
}

func TestPowerShellInstallerDownloadsReleaseInBackground(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/asset" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("release binary"))
	}))
	defer server.Close()
	runWindowsInstallerFixture(t, `param($Installer, $Fixture, $Server)
$ErrorActionPreference = 'Stop'
$tokens = $null; $errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($Installer, [ref]$tokens, [ref]$errors)
if ($errors.Count) { throw ($errors | Out-String) }
foreach ($name in @('Start-BackgroundDownload', 'Stop-BackgroundDownload', 'Receive-BackgroundDownload')) {
 $definition = $ast.Find({param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq $name}, $true)
 Invoke-Expression $definition.Extent.Text
}
function Get-SolomonTempDir { $Fixture }
$target = Join-Path $Fixture 'solomon.exe'
$download = Start-BackgroundDownload "$Server/asset"
if (Receive-BackgroundDownload -Download $download -Url "$Server/other" -Destination $target) { throw 'Accepted another URL' }
if (-not (Receive-BackgroundDownload -Download $download -Url "$Server/asset" -Destination $target)) { throw 'Download failed' }
if ([IO.File]::ReadAllText($target) -ne 'release binary') { throw 'Invalid content' }
Stop-BackgroundDownload $download
Remove-Item -LiteralPath $target
$download = Start-BackgroundDownload "$Server/missing"
if (Receive-BackgroundDownload -Download $download -Url "$Server/missing" -Destination $target) { throw 'Accepted HTTP 404' }
if (Test-Path -LiteralPath $target) { throw 'Failed download reached the target' }
Stop-BackgroundDownload $download
Stop-BackgroundDownload (Start-BackgroundDownload "$Server/asset")
Stop-BackgroundDownload $null
if (Get-ChildItem -LiteralPath $Fixture -Filter 'solomon-background-*') { throw 'Temporary file leaked' }
`, server.URL)
}
