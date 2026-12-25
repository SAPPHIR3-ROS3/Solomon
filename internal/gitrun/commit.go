package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
)

type commitPlan struct {
	settings  []setting
	root      string
	sandbox   bool
	hostHooks []hookFile
}

func planCommit(ctx context.Context, dir string) (commitPlan, error) {
	var all []setting
	var settingsErr error
	var group sync.WaitGroup
	group.Go(func() { all, settingsErr = settings(ctx, dir) })
	directory, err := hooksDirectory(ctx, dir)
	group.Wait()
	if err := errors.Join(settingsErr, err); err != nil {
		return commitPlan{}, err
	}
	plan := commitPlan{settings: all}
	hooks := activeHooks(directory, "commit")
	programs := len(repositoryPrograms(all)) > 0
	plan.root, plan.sandbox = sandboxRoot(dir)
	if runtime.GOOS == "windows" && (programs || len(hooks) > 0) || hooksOutside(plan.root, directory, hooks) {
		plan.sandbox = false
	}
	if plan.sandbox {
		return plan, nil
	}
	if programs {
		return plan, ErrRepositoryPrograms
	}
	plan.hostHooks = hooks
	return plan, nil
}

func Commit(ctx context.Context, dir, message, approvedHooks string) error {
	plan, err := planCommit(ctx, dir)
	if err != nil {
		return err
	}
	all, root := plan.settings, plan.root
	if !plan.sandbox {
		run := host
		if len(plan.hostHooks) > 0 {
			if approvedHooks == "" {
				return ErrHooksUnapproved
			}
			if approvedHooks != digest(plan.hostHooks) {
				return ErrHooksChanged
			}
			run = hostWithHooks
		}
		cmd := run(ctx, dir, signingPrograms(all), "commit", "-m", message)
		cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
		output, err := cmd.CombinedOutput()
		return withDetail(err, output)
	}
	previous, _ := head(ctx, dir)
	output, problems, err := sandboxed(ctx, root, dir, all, "-c", "commit.gpgSign=false", "commit", "-m", message)
	if err != nil {
		return withDetail(err, append(problems, output...))
	}
	if signed, _ := plain(ctx, dir, "config", "--type=bool", "--get", "commit.gpgSign").Output(); strings.TrimSpace(string(signed)) != "true" {
		return nil
	}
	created, err := head(ctx, dir)
	if err != nil {
		return err
	}
	update := func(ctx context.Context, args ...string) error {
		_, problems, err := sandboxed(ctx, root, dir, all, append([]string{"update-ref"}, args...)...)
		return withDetail(err, problems)
	}
	signed, err := sign(ctx, dir, created, signingPrograms(all))
	if err == nil {
		err = update(ctx, "-m", "commit: sign", "HEAD", signed, created)
	}
	if err == nil {
		return nil
	}
	undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	args := []string{"-m", "commit: undo unsigned", "HEAD", previous, created}
	if previous == "" {
		args = []string{"-d", "HEAD", created}
	}
	if undoErr := update(undo, args...); undoErr != nil {
		return fmt.Errorf("sign the commit: %w; the unsigned commit %s is still in place: %v", err, created, undoErr)
	}
	return fmt.Errorf("sign the commit: %w", err)
}

func head(ctx context.Context, dir string) (string, error) {
	output, err := Read(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD").Output()
	return strings.TrimSpace(string(output)), err
}

func signingPrograms(all []setting) []string {
	programs := map[string]string{"gpg.program": "gpg", "gpg.openpgp.program": "", "gpg.x509.program": "gpgsm", "gpg.ssh.program": "ssh-keygen", "gpg.ssh.defaultkeycommand": ""}
	for _, item := range all {
		if _, known := programs[item.key]; known && (item.scope == "system" || item.scope == "global") {
			programs[item.key] = item.value
		}
	}
	if programs["gpg.openpgp.program"] == "" {
		programs["gpg.openpgp.program"] = programs["gpg.program"]
	}
	var overrides []string
	for key, value := range programs {
		overrides = append(overrides, key+"="+value)
	}
	return overrides
}

func sign(ctx context.Context, dir, commit string, programs []string) (string, error) {
	raw, err := Read(ctx, dir, "cat-file", "commit", commit).Output()
	if err != nil {
		return "", err
	}
	header, message, found := bytes.Cut(raw, []byte("\n\n"))
	if !found {
		return "", errors.New("unexpected commit format")
	}
	args := []string{"commit-tree", "-S", "-F", "-"}
	environment := []string{"GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=none"}
	for _, line := range strings.Split(string(header), "\n") {
		name, value, _ := strings.Cut(line, " ")
		switch name {
		case "tree":
			args = append(args, value)
		case "parent":
			args = append(args, "-p", value)
		case "encoding":
			programs = append(programs, "i18n.commitEncoding="+value)
		case "author", "committer":
			person, date, ok := strings.Cut(value, "> ")
			account, email, named := strings.Cut(person, " <")
			if !ok || !named {
				return "", errors.New("unexpected commit identity")
			}
			prefix := "GIT_" + strings.ToUpper(name) + "_"
			environment = append(environment, prefix+"NAME="+account, prefix+"EMAIL="+email, prefix+"DATE=@"+date)
		}
	}
	cmd := host(ctx, dir, programs, args...)
	cmd.Env = append(cmd.Environ(), environment...)
	cmd.Stdin = bytes.NewReader(message)
	var problems bytes.Buffer
	cmd.Stderr = &problems
	output, err := cmd.Output()
	return strings.TrimSpace(string(output)), withDetail(err, problems.Bytes())
}
