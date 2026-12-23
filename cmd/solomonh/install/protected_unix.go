//go:build linux || darwin

package install

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

func installProtected(ctx context.Context, source, digest string, localTest bool, elevation Elevation, output io.Writer) error {
	directory, name := "/usr/local/libexec/solomon", "solomonh"
	if runtime.GOOS == "darwin" {
		directory, name = "/Library/PrivilegedHelperTools", "org.solomon.solomonh"
	}
	const script = `
set -eu
PATH=/usr/bin:/bin:/usr/sbin:/sbin
export PATH
source=$1 digest=$2 directory=$3 name=$4 system=$5 local_test=$6 service_install=$7 definition=$8
umask 022
check_directory() {
  test -d "$1"
  test ! -L "$1"
  if [ "$system" = darwin ]; then
    attributes=$(stat -f '%u %Lp' "$1")
  else
    attributes=$(stat -c '%u %a' "$1")
  fi
  set -- $attributes
  test "$1" = 0 && test "$((0$2 & 022))" = 0
}
ensure_directory() {
  if [ "$1" != / ]; then
    parent=${1%/*}
    ensure_directory "${parent:-/}"
  fi
  if [ ! -e "$1" ] && [ ! -L "$1" ]; then mkdir -m 755 "$1"; fi
  check_directory "$1"
}
ensure_directory "$directory"
stage=$(mktemp "$directory/.solomonh.XXXXXXXX")
trap 'rm -f -- "$stage"' EXIT
install -m 600 "$source" "$stage"
if [ "$system" = darwin ]; then
  actual=$(shasum -a 256 "$stage")
else
  actual=$(sha256sum "$stage")
fi
test "${actual%% *}" = "$digest"
chmod 755 "$stage"
test ! -d "$directory/$name"
mv -f -- "$stage" "$directory/$name"
marker="$directory/$name.test-sha256"
if [ "$local_test" = true ]; then
  stage=$(mktemp "$directory/.solomonh-test.XXXXXXXX")
  printf '%s\n' "$digest" > "$stage"
  chmod 644 "$stage"
  test ! -d "$marker"
  mv -f -- "$stage" "$marker"
else
  rm -f -- "$marker"
fi
# Helpers up to v2026.1215.0 r6 have no service.
if LC_ALL=C grep -aqF -e "$service_install" "$directory/$name"; then
  "$directory/$name" "$service_install"
elif [ -e "$definition" ]; then
  if [ "$system" = darwin ]; then
    /bin/launchctl bootout system/org.solomon.solomonh || true
  else
    case "$definition" in
      /etc/init.d/*)
        rc-service solomonh stop || true
        rc-update delete solomonh default || true
        ;;
      */start-vault)
        for process in /proc/[0-9]*; do
          case "$(readlink "$process/exe" || true)" in
            "$directory/$name"*) kill "${process#/proc/}" || true ;;
          esac
        done
        ;;
      *) systemctl disable --now solomonh.service || true ;;
    esac
  fi
  rm -f -- "$definition"
fi
`
	args := []string{"-c", script, "install-solomonh", source, digest, directory, name, runtime.GOOS, strconv.FormatBool(localTest), vault.InstallCommand, vault.ServiceDefinition()}
	if os.Geteuid() != 0 && elevation == GraphicalElevation {
		return agentpermissions.Elevate(ctx, "/bin/sh", args)
	}
	return runAsRoot(ctx, output, "/bin/sh", args...)
}

// ensureService repairs the vault service of the installed helper.
func ensureService(ctx context.Context, installed string, output io.Writer) error {
	if vault.ServiceReady(ctx) == nil {
		return nil
	}
	data, err := os.ReadFile(installed)
	if err != nil || !bytes.Contains(data, []byte(vault.InstallCommand)) {
		return err
	}
	fmt.Fprintln(output, "Repairing the solomonh service requires administrator authorization.")
	return runAsRoot(ctx, output, installed, vault.InstallCommand)
}

func runAsRoot(ctx context.Context, output io.Writer, name string, args ...string) error {
	line, err := agentpermissions.RootCommand(append([]string{name}, args...)...)
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, line[0], line[1:]...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, output, output
	return command.Run()
}
