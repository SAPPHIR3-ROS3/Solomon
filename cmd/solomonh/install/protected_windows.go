package install

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/wfp"
	"golang.org/x/sys/windows"
)

func quote(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }

func installProtected(ctx context.Context, source, digest string, localTest bool, _ Elevation, output io.Writer) error {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return err
	}
	script := fmt.Sprintf("$source = %s\n$digest = %s\n$directory = %s\n$localTest = $%t\n", quote(source), quote(digest), quote(filepath.Join(root, "Solomon")), localTest) + `
$ErrorActionPreference = 'Stop'
$admins = [System.Security.Principal.SecurityIdentifier]::new('S-1-5-32-544')
$trusted = @('S-1-5-32-544','S-1-5-18','S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464')
function Assert-ProtectedDirectory($path) {
    $info = Get-Item -LiteralPath $path
    if (-not $info.PSIsContainer -or ($info.Attributes -band [IO.FileAttributes]::ReparsePoint)) { throw "Unsafe helper directory: $path" }
    $acl = Get-Acl -LiteralPath $path
    if ($acl.GetOwner([System.Security.Principal.SecurityIdentifier]).Value -notin $trusted) { throw "Unsafe helper directory owner: $path" }
    foreach ($rule in $acl.GetAccessRules($true, $true, [System.Security.Principal.SecurityIdentifier])) {
        if ($rule.AccessControlType -eq 'Allow' -and -not ($rule.PropagationFlags -band [System.Security.AccessControl.PropagationFlags]::InheritOnly) -and
            ($rule.FileSystemRights -band 0x500D0156) -and $rule.IdentityReference.Value -notin $trusted) { throw "Unsafe helper directory access: $path" }
    }
}
function Assert-ProtectedFileDestination($path) {
    $info = Get-Item -LiteralPath $path -Force
    if ($info.PSIsContainer -or ($info.Attributes -band [IO.FileAttributes]::ReparsePoint)) { throw "Unsafe helper destination: $path" }
}
function Publish-ProtectedFile($stage, $destination, $acl) {
    Set-Acl -LiteralPath $stage -AclObject $acl
    if (Test-Path -LiteralPath $destination) {
        Assert-ProtectedFileDestination $destination
        Set-Acl -LiteralPath $destination -AclObject $acl
        [IO.File]::Replace($stage, $destination, [NullString]::Value)
    } else {
        [IO.File]::Move($stage, $destination)
    }
}
Assert-ProtectedDirectory (Split-Path -Parent $directory)
if (-not (Test-Path -LiteralPath $directory)) {
    [void][IO.Directory]::CreateDirectory($directory)
    $acl = Get-Acl -LiteralPath $directory
    $acl.SetOwner($admins)
    Set-Acl -LiteralPath $directory -AclObject $acl
}
Assert-ProtectedDirectory $directory
$stageDirectory = Join-Path $directory ('.solomonh-' + [Guid]::NewGuid().ToString('N'))
[void][IO.Directory]::CreateDirectory($stageDirectory)
try {
    $private = [System.Security.AccessControl.DirectorySecurity]::new()
    $private.SetSecurityDescriptorSddlForm('O:BAD:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)')
    Set-Acl -LiteralPath $stageDirectory -AclObject $private
    $stage = Join-Path $stageDirectory 'solomonh.exe'
    [IO.File]::Copy($source, $stage)
    if ((Get-FileHash -LiteralPath $stage -Algorithm SHA256).Hash -ne $digest) { throw 'Staged helper failed integrity verification' }
    $public = [System.Security.AccessControl.FileSecurity]::new()
    $public.SetSecurityDescriptorSddlForm('O:BAD:P(A;;FA;;;BA)(A;;FA;;;SY)(A;;FRFX;;;BU)')
    $destination = Join-Path $directory 'solomonh.exe'
    $marker = "$destination.test-sha256"
    $service = Get-Service -Name SolomonWFP -ErrorAction SilentlyContinue
    $restart = $service -and $service.Status -eq 'Running'
    if ($restart) { Stop-Service -Name SolomonWFP -Force }
    try {
        Publish-ProtectedFile $stage $destination $public
    } catch {
        if ($restart) { Start-Service -Name SolomonWFP -ErrorAction SilentlyContinue }
        throw
    }
    if ($localTest) {
        $stagedMarker = Join-Path $stageDirectory 'test-sha256'
        [IO.File]::WriteAllText($stagedMarker, $digest, [Text.Encoding]::ASCII)
        $readOnly = [System.Security.AccessControl.FileSecurity]::new()
        $readOnly.SetSecurityDescriptorSddlForm('O:BAD:P(A;;FA;;;BA)(A;;FA;;;SY)(A;;FR;;;BU)')
        Publish-ProtectedFile $stagedMarker $marker $readOnly
    } elseif (Test-Path -LiteralPath $marker) {
        Assert-ProtectedFileDestination $marker
        Remove-Item -LiteralPath $marker -Force
    }
    & $destination wfp-install
    if ($LASTEXITCODE -ne 0) { throw 'SolomonWFP service installation failed' }
} finally {
    Remove-Item -LiteralPath $stageDirectory -Force -Recurse
}
`
	return runElevated(ctx, script, output)
}

func ensureFilterService(ctx context.Context, installed string, output io.Writer) error {
	if wfp.Ready(installed) == nil {
		return nil
	}
	fmt.Fprintln(output, "Repairing the SolomonWFP service requires administrator authorization.")
	return runElevated(ctx, fmt.Sprintf("$ErrorActionPreference = 'Stop'\n& %s wfp-install\nexit $LASTEXITCODE\n", quote(installed)), output)
}

func runElevated(ctx context.Context, script string, output io.Writer) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	powershell := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	encode := func(value string) string {
		units := utf16.Encode([]rune(value))
		data := make([]byte, len(units)*2)
		for index, unit := range units {
			binary.LittleEndian.PutUint16(data[index*2:], unit)
		}
		return base64.StdEncoding.EncodeToString(data)
	}
	launch := fmt.Sprintf("$ErrorActionPreference='Stop'; $p=Start-Process -FilePath %s -ArgumentList '-NoProfile -NonInteractive -EncodedCommand %s' -Verb RunAs -Wait -PassThru; exit $p.ExitCode", quote(powershell), encode(script))
	command := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive", "-EncodedCommand", encode(launch))
	command.Stdout, command.Stderr = output, output
	return command.Run()
}
