//go:build linux || darwin

package install

import (
	"context"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
)

func installProtected(ctx context.Context, source, digest string, localTest bool, elevation Elevation, output io.Writer) error {
	directory, name := "/usr/local/libexec/solomon", "solomonh"
	if runtime.GOOS == "darwin" {
		directory, name = "/Library/PrivilegedHelperTools", "org.solomon.solomonh"
	}
	const script = `
set -eu
source=$1 digest=$2 directory=$3 name=$4 system=$5 local_test=$6
umask 022
check_directory() {
  test -d "$1"
  test ! -L "$1"
  if [ "$system" = darwin ]; then
    attributes=$(/usr/bin/stat -f '%u %Lp' "$1")
  else
    attributes=$(/usr/bin/stat -c '%u %a' "$1")
  fi
  set -- $attributes
  test "$1" = 0 && test "$((0$2 & 022))" = 0
}
ensure_directory() {
  if [ "$1" != / ]; then
    parent=${1%/*}
    ensure_directory "${parent:-/}"
  fi
  if [ ! -e "$1" ] && [ ! -L "$1" ]; then /bin/mkdir -m 755 "$1"; fi
  check_directory "$1"
}
ensure_directory "$directory"
stage=$(/usr/bin/mktemp "$directory/.solomonh.XXXXXXXX")
trap '/bin/rm -f -- "$stage"' EXIT
/usr/bin/install -m 600 "$source" "$stage"
if [ "$system" = darwin ]; then
  actual=$(/usr/bin/shasum -a 256 "$stage")
else
  actual=$(/usr/bin/sha256sum "$stage")
fi
test "${actual%% *}" = "$digest"
/bin/chmod 755 "$stage"
test ! -d "$directory/$name"
/bin/mv -f -- "$stage" "$directory/$name"
marker="$directory/$name.test-sha256"
if [ "$local_test" = true ]; then
  stage=$(/usr/bin/mktemp "$directory/.solomonh-test.XXXXXXXX")
  printf '%s\n' "$digest" > "$stage"
  /bin/chmod 644 "$stage"
  test ! -d "$marker"
  /bin/mv -f -- "$stage" "$marker"
else
  /bin/rm -f -- "$marker"
fi
`
	args := []string{"-c", script, "install-solomonh", source, digest, directory, name, runtime.GOOS, strconv.FormatBool(localTest)}
	if os.Geteuid() != 0 && elevation == GraphicalElevation {
		return agentpermissions.Elevate(ctx, "/bin/sh", args)
	}
	command := exec.CommandContext(ctx, "/bin/sh", args...)
	if os.Geteuid() != 0 {
		command = exec.CommandContext(ctx, "/usr/bin/sudo", append([]string{"/bin/sh"}, args...)...)
	}
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, output, output
	return command.Run()
}

func ensureFilterService(context.Context, string, io.Writer) error { return nil }
