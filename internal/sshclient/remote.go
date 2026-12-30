package sshclient

import (
	"encoding/base64"
	"strings"
)

const (
	drainInput = "cat >/dev/null; exec </dev/null\n"
	bootstrap  = "-Command \"Set-Variable ProgressPreference SilentlyContinue; [Console]::OutputEncoding = [Text.Encoding]::UTF8; . ([ScriptBlock]::Create([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::ReadLine())))); if (Get-Variable LASTEXITCODE -ErrorAction Ignore) { exit (Get-Variable LASTEXITCODE -ValueOnly) }\" ; exit $LASTEXITCODE"
)

func (r *Request) remote() (command, input string) {
	if r.windows() {
		return r.Shell + " -NoProfile -NonInteractive -ExecutionPolicy Bypass -OutputFormat Text " + bootstrap,
			base64.StdEncoding.EncodeToString([]byte(r.Script)) + "\n"
	}
	if r.SudoPassword != "" {
		return "sudo -k -S -p '' " + r.Shell + " -c " + quote(drainInput+r.Script), ""
	}
	return r.Shell + " -c " + quote(r.Script), ""
}

func quote(value string) string {
	return "'" + strings.NewReplacer("'", `'"'"'`, `\`, `'"\\"'`).Replace(value) + "'"
}
