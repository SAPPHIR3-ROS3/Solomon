package webbridge

import (
	"os"
	"os/exec"
	"runtime"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
)

func configureForwarding(cmd *exec.Cmd, socksAddr, udpAddr, parent string, prependPath bool) (func(), error) {
	executable, err := childproc.Executable()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(parent, tunnel.ShimDirPattern)
	cleanup := func() {}
	if err == nil {
		cleanup = func() { _ = os.RemoveAll(dir) }
		if tunnel.WriteShims(dir, executable) != nil {
			cleanup()
			dir = ""
		}
	} else {
		dir = ""
	}
	env := cmd.Environ()
	socksURL := "socks5h://" + socksAddr
	env = setEnvVar(env, "ALL_PROXY", socksURL)
	env = setEnvVar(env, "all_proxy", socksURL)
	env = setEnvVar(env, tunnel.ProxyEnv, socksAddr)
	if udpAddr != "" {
		env = setEnvVar(env, tunnel.UDPEnv, udpAddr)
	}
	if dir == "" {
		cmd.Env = env
		return cleanup, nil
	}
	env = setEnvVar(env, tunnel.ShimEnv, dir)
	if prependPath {
		path := dir
		if current := getEnvVar(env, "PATH"); current != "" {
			path += string(os.PathListSeparator) + current
		}
		env = setEnvVar(env, "PATH", path)
	}
	if runtime.GOOS != "windows" && getEnvVar(env, "RSYNC_RSH") == "" {
		env = setEnvVar(env, "RSYNC_RSH", tunnel.ShimPath(dir, "ssh"))
	}
	if getEnvVar(env, "GIT_SSH_COMMAND") == "" && getEnvVar(env, "GIT_SSH") == "" {
		env = setEnvVar(env, "GIT_SSH_COMMAND", tunnel.GitSSHCommand(dir, executable))
	}
	cmd.Env = env
	return cleanup, nil
}
