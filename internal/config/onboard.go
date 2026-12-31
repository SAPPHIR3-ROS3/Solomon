package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

var ErrOnboardProviderSkipped = errors.New("onboard provider skipped")

func EmptyRoot() *Root {
	return &Root{
		SubagentTimeoutMinutes:    DefaultSubagentTimeoutMinutes,
		CompactionThresholdTokens: DefaultCompactionThresholdTokens,
	}
}

func ConfigExists() (bool, error) {
	cfgPath, err := paths.ConfigPath()
	if err != nil {
		return false, err
	}
	_, err = os.Stat(cfgPath)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

func EnsureDefaultFile() error {
	exists, err := ConfigExists()
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return Save(EmptyRoot())
}

func LoadStartup() (*Root, bool, error) {
	existed, err := ConfigExists()
	if err != nil {
		return nil, false, err
	}
	if err := EnsureDefaultFile(); err != nil {
		return nil, existed, err
	}
	cfg, err := LoadOptional()
	return cfg, existed, err
}

func LoadOptional() (*Root, error) { return loadOptional(Load) }

func LoadOptionalWithoutSecrets() (*Root, error) { return loadOptionalWithoutSecrets() }

func loadOptionalWithoutSecrets() (*Root, error) { return loadOptional(loadWithoutSecrets) }

func loadOptional(load func() (*Root, error)) (*Root, error) {
	cfgPath, err := paths.ConfigPath()
	if err != nil {
		return nil, err
	}
	if _, statErr := os.Stat(cfgPath); statErr != nil {
		if os.IsNotExist(statErr) {
			return EmptyRoot(), nil
		}
		return nil, statErr
	}
	return load()
}

func NeedsOnboard(r *Root) bool {
	if r == nil || len(r.Providers) == 0 {
		return true
	}
	if strings.TrimSpace(r.Current.Model) == "" {
		return true
	}
	p := lookupProvider(r, r.Current.Provider)
	if p == nil {
		return true
	}
	if strings.TrimSpace(p.BaseURL) == "" {
		return true
	}
	if !ProviderCredentialsReady(p) {
		return true
	}
	return false
}

// SetupError says why r cannot reach a model yet, or nil. Credentials that are
// in the vault but cannot be read now, or are withheld because the address
// changed, are not an incomplete setup.
func SetupError(r *Root) error {
	if !NeedsOnboard(r) {
		if p := lookupProvider(r, r.Current.Provider); p.SecretProblem != "" {
			return fmt.Errorf("%s: %s", p.Name, p.SecretProblem)
		}
		return nil
	}
	if err := CredentialsUnavailable(r); err != nil {
		return err
	}
	return errors.New("config not set up; use /onboard")
}

// CredentialsUnavailable is not nil when the credentials are all that is
// missing from r and the last load could not read the stored ones.
func CredentialsUnavailable(r *Root) error {
	reason := SecretsUnavailable()
	if reason == nil || r == nil || strings.TrimSpace(r.Current.Model) == "" {
		return nil
	}
	p := lookupProvider(r, r.Current.Provider)
	if p == nil || strings.TrimSpace(p.BaseURL) == "" || ProviderCredentialsReady(p) {
		return nil
	}
	switch {
	case errors.Is(reason, vault.ErrLocked):
		return errors.New("the vault with your credentials is locked; unlock it with: solomon vault unlock")
	case errors.Is(reason, ErrDaemonOff):
		return errors.New("the vault with your credentials needs the Solomon daemon; start it with: solomon server start")
	}
	return fmt.Errorf("the credentials of %s are unavailable: %w", p.Name, reason)
}

func lookupProvider(r *Root, name string) *Provider {
	if r == nil || len(r.Providers) == 0 {
		return nil
	}
	if p := ProviderByName(r, name); p != nil {
		return p
	}
	first := FirstProviderName(r)
	if first == "" {
		return nil
	}
	return ProviderByName(r, first)
}

func WriteConfigSetupWarning(w io.Writer, r *Root) {
	if w == nil || !NeedsOnboard(r) {
		return
	}
	if err := CredentialsUnavailable(r); err != nil {
		fmt.Fprintf(w, "warning: %v\n", err)
		return
	}
	var missing []string
	if len(r.Providers) == 0 {
		missing = append(missing, "providers")
	} else {
		if strings.TrimSpace(r.Current.Model) == "" {
			missing = append(missing, "current.model")
		}
		if strings.TrimSpace(r.Current.Provider) == "" {
			missing = append(missing, "current.provider")
		}
		p := lookupProvider(r, r.Current.Provider)
		if p == nil {
			missing = append(missing, "providers")
		} else {
			if strings.TrimSpace(p.Name) == "" {
				missing = append(missing, "providers[].name")
			}
			if strings.TrimSpace(p.BaseURL) == "" {
				missing = append(missing, "providers[].base_url")
			}
			if !ProviderCredentialsReady(p) {
				if p.IsOAuthProvider() {
					missing = append(missing, "providers[].oauth tokens")
				} else {
					missing = append(missing, "providers[].api_key")
				}
			}
		}
	}
	fmt.Fprintf(w, "warning: LLM setup incomplete (%s); use /onboard or edit ~/.solomon/config.toml\n", strings.Join(missing, ", "))
}

func PrintConfigSkipHint(out io.Writer, topic string) {
	if out == nil {
		out = os.Stdout
	}
	switch topic {
	case "user_name":
		fmt.Fprintln(out, "Skipped. Configure later: /name <your name>  —  or in ~/.solomon/config.toml: user_name = \"...\"")
	case "roles_table":
		fmt.Fprintln(out, "Skipped. Configure later: /add subagent  —  or in ~/.solomon/config.toml under [roles.table]")
	case "provider":
		fmt.Fprintln(out, "Skipped. Configure later: /onboard or /connect  —  or in ~/.solomon/config.toml:")
		fmt.Fprintln(out, "  [providers.my-provider]")
		fmt.Fprintln(out, "  base_url = \"https://...\"")
		fmt.Fprintln(out, "  api_key = \"...\"")
		fmt.Fprintln(out, "  api_protocol = \"openai\"  # or \"anthropic\"")
		fmt.Fprintln(out, "  [current]")
		fmt.Fprintln(out, "  provider = \"...\"")
		fmt.Fprintln(out, "  model = \"...\"")
	case "response_language":
		fmt.Fprintf(out, "Skipped. Configure later: /language <language>  —  or in ~/.solomon/config.toml: response_language = \"%s\"\n", DefaultResponseLanguage())
	case "current_model":
		fmt.Fprintln(out, "Skipped. Configure later: /models  —  or in ~/.solomon/config.toml under [current]: provider = \"...\" and model = \"...\"")
	default:
		fmt.Fprintln(out, "Skipped. Configure later: /onboard or edit ~/.solomon/config.toml")
	}
}

type OnboardResult struct {
	UserName                  string
	ResponseLanguage          string
	SubagentTimeoutMinutes    int
	CompactionThresholdTokens int64
	NewProvider               *Provider
	SwitchCurrent             bool
	CurrentProvider           string
	CurrentModel              string
	RolesTableCharacteristics []string
}

func ApplyOnboardMerge(dst *Root, res *OnboardResult) {
	if dst == nil || res == nil {
		return
	}
	dst.UserName = res.UserName
	dst.ResponseLanguage = res.ResponseLanguage
	dst.SubagentTimeoutMinutes = res.SubagentTimeoutMinutes
	dst.CompactionThresholdTokens = res.CompactionThresholdTokens
	if res.NewProvider != nil {
		AppendOrUpdateProvider(dst, *res.NewProvider)
	}
	if res.SwitchCurrent {
		dst.Current = Current{Provider: res.CurrentProvider, Model: res.CurrentModel}
	}
	if len(res.RolesTableCharacteristics) > 0 {
		dst.Roles.Table.Characteristics = res.RolesTableCharacteristics
	}
}

func isSkipInput(s string) bool {
	return strings.EqualFold(strings.TrimSpace(s), "skip")
}

func readOnboardLine(pio PromptIO, prompt string) (string, error) {
	line, err := ReadPromptLine(pio, prompt)
	if err != nil {
		if err == io.EOF {
			return "", fmt.Errorf("unexpected end of input")
		}
		return "", err
	}
	return line, nil
}

func readRequiredOrSkip(pio PromptIO, prompt string) (value string, skipped bool, err error) {
	return requireOrSkip(pio, prompt, readOnboardLine)
}

func requireOrSkip(pio PromptIO, prompt string, read func(PromptIO, string) (string, error)) (value string, skipped bool, err error) {
	out := pio.promptOut()
	for {
		line, err := read(pio, prompt)
		if err != nil {
			return "", false, err
		}
		if isSkipInput(line) {
			return "", true, nil
		}
		if line == "" {
			fmt.Fprintln(out, "Required: enter a value or type skip.")
			continue
		}
		return line, false, nil
	}
}

func readRequired(pio PromptIO, prompt string) (string, error) {
	return require(pio, prompt, readOnboardLine)
}

func require(pio PromptIO, prompt string, read func(PromptIO, string) (string, error)) (string, error) {
	out := pio.promptOut()
	for {
		line, err := read(pio, prompt)
		if err != nil {
			return "", err
		}
		if line == "" {
			fmt.Fprintln(out, "Required: enter a value.")
			continue
		}
		return line, nil
	}
}

type OnboardOpts struct {
	RequireProvider bool
}

func RunOnboardWizard(pio PromptIO, existing *Root, opts OnboardOpts) (*OnboardResult, error) {
	out := pio.promptOut()
	res := &OnboardResult{
		SubagentTimeoutMinutes:    DefaultSubagentTimeoutMinutes,
		CompactionThresholdTokens: DefaultCompactionThresholdTokens,
	}
	nameLine, err := readOnboardLine(pio, "Your name (skip for default): ")
	if err != nil {
		return nil, err
	}
	if isSkipInput(nameLine) {
		PrintConfigSkipHint(out, "user_name")
	} else {
		res.UserName = nameLine
	}
	langLine, err := readOnboardLine(pio, fmt.Sprintf("Assistant response language [%s] (skip for default): ", DefaultResponseLanguage()))
	if err != nil {
		return nil, err
	}
	if isSkipInput(langLine) {
		PrintConfigSkipHint(out, "response_language")
	} else if langLine != "" {
		res.ResponseLanguage = langLine
	}
	setupLine, err := readOnboardLine(pio, "Set up subagent score table now? [Y/n]: ")
	if err != nil {
		return nil, err
	}
	if setupLine == "" || strings.EqualFold(strings.TrimSpace(setupLine), "y") || strings.EqualFold(strings.TrimSpace(setupLine), "yes") {
		chosen, err := RunRolesTableWizard(pio, existing)
		if err != nil {
			if errors.Is(err, ErrRolesTableSkipped) {
				PrintConfigSkipHint(out, "roles_table")
			} else {
				return nil, err
			}
		} else {
			res.RolesTableCharacteristics = chosen
		}
	} else {
		PrintConfigSkipHint(out, "roles_table")
	}
	return res, nil
}

func ConfirmOnboardRerun(pio PromptIO) (bool, error) {
	line, err := ReadPromptLine(pio, "Re-run onboarding will update profile fields and may add a provider. Continue? [y/N]: ")
	if err != nil {
		if err == io.EOF {
			return false, nil
		}
		return false, err
	}
	switch strings.ToLower(line) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}
