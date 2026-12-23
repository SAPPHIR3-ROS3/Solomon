package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

// The MCP configuration files decide which MCP keys the vault holds. A secret
// written in a file moves to the vault, a key follows the name of its server
// and variable, and a key no file references is deleted.
//
// ~/.solomon/mcp.json uses the keys mcp.<server>.<name>. Every other file
// (SOLOMON_MCP_CONFIG) has a space of its own, so two files never compete for a
// key; the entry <space>.file holds its path, so the daemon still finds the
// file when no session uses it.

const defaultSpace = "mcp"

// AlignThroughDaemon, when set, has the daemon align the vault with the file at
// path. Copying a key needs its value, which only the daemon has.
var AlignThroughDaemon func(ctx context.Context, path string) error

var lastAlignError atomic.Value

// alignVault runs before a configuration file is read. When it fails the file
// stays as it is, and plain values in it keep working.
func alignVault(path string) {
	if !config.HasSecretBackend() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Without the vault there is nothing to align; config reports the reason.
	if _, err := config.SecretEntries(ctx); err != nil {
		return
	}
	path, err := filepath.Abs(path)
	if err == nil {
		if AlignThroughDaemon != nil {
			err = AlignThroughDaemon(ctx, path)
		} else {
			err = AlignVault(ctx, config.CurrentSecretBackend(), path)
		}
	}
	message := ""
	if err != nil {
		message = err.Error()
	}
	// Loads are frequent; report each new reason once.
	if previous, _ := lastAlignError.Swap(message).(string); message != "" && previous != message {
		logging.Log(logging.WARNING_LOG_LEVEL, "aligning the vault with the MCP configuration failed", logging.LogOptions{Params: map[string]any{"path": path, "err": message}})
	}
}

// keySpace returns the first part of the vault keys of the file at path.
func keySpace(path string) string {
	path = canonicalPath(path)
	if standard, err := paths.DefaultMCPConfigPath(); err == nil && canonicalPath(standard) == path {
		return defaultSpace
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	name = unsafeSpaceChars.ReplaceAllString(name, "_")
	if len(name) > 30 {
		name = name[:30]
	}
	sum := sha256.Sum256([]byte(path))
	return "mcp-" + name + "-" + hex.EncodeToString(sum[:4])
}

var unsafeSpaceChars = regexp.MustCompile(`[^A-Za-z0-9_]+`)

func canonicalPath(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

func keySpaceOf(key string) string {
	space, _, _ := strings.Cut(key, ".")
	return space
}

// spaceFile returns the space whose file entry key is, or "".
func spaceFile(key string) string {
	space, rest, _ := strings.Cut(key, ".")
	if rest == "file" && strings.HasPrefix(space, "mcp-") {
		return space
	}
	return ""
}

// knownFiles lists the configuration files the vault holds secrets for.
func knownFiles(entries map[string]string) []string {
	var files []string
	if standard, err := paths.DefaultMCPConfigPath(); err == nil {
		files = append(files, standard)
	}
	for _, key := range slices.Sorted(maps.Keys(entries)) {
		if spaceFile(key) != "" {
			files = append(files, entries[key])
		}
	}
	return files
}

type configFile struct {
	path, space string
	// missing: the file was deleted. unreadable: its content is not known,
	// for example while it is being edited or its drive is not connected.
	missing, unreadable bool
	raw                 []byte
	texts               []configText
	servers             map[string]bool
}

func readConfigFile(path, space string) *configFile {
	file := &configFile{path: path, space: space}
	raw, err := os.ReadFile(path)
	if err != nil {
		_, linkErr := os.Lstat(path)
		_, parentErr := os.Stat(filepath.Dir(path))
		file.missing = errors.Is(linkErr, os.ErrNotExist) && parentErr == nil
		file.unreadable = !file.missing
		return file
	}
	file.load(raw)
	return file
}

func (f *configFile) load(raw []byte) {
	texts, servers, err := scanConfig(raw, f.space)
	f.raw, f.texts, f.servers, f.unreadable = raw, texts, servers, err != nil
}

func (f *configFile) references() map[string]bool {
	used := map[string]bool{}
	for _, text := range f.texts {
		for _, key := range referencedKeys(text.value) {
			used[key] = true
		}
	}
	return used
}

var alignMu sync.Mutex

// AlignVault aligns the vault with every known configuration file and with the
// one at path, if not empty. backend must hold real values.
func AlignVault(ctx context.Context, backend config.SecretBackend, path string) error {
	alignMu.Lock()
	defer alignMu.Unlock()
	entries, err := backend.Entries(ctx)
	if err != nil {
		return err
	}
	files := map[string]*configFile{}
	add := func(space, path string) {
		if files[space] == nil {
			files[space] = readConfigFile(path, space)
		}
	}
	if standard, err := paths.DefaultMCPConfigPath(); err == nil {
		add(defaultSpace, standard)
	}
	if path != "" {
		if space := keySpace(path); space != defaultSpace {
			add(space, path)
		}
	}
	for key, value := range entries {
		if space := spaceFile(key); space != "" {
			add(space, value)
		}
	}
	var failed error
	for _, space := range slices.Sorted(maps.Keys(files)) {
		if err := alignFile(ctx, backend, entries, files, files[space]); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", files[space].path, err))
		}
	}
	return errors.Join(failed, dropUnused(ctx, backend, entries, files))
}

// alignFile stores the plain secrets of file and renames the keys that no
// longer match their server or variable, then writes the references.
func alignFile(ctx context.Context, backend config.SecretBackend, entries map[string]string, files map[string]*configFile, file *configFile) error {
	if file.missing || file.unreadable {
		return nil
	}
	if changes, _ := planFile(entries, files, file); len(changes) == 0 {
		return nil
	}
	undo := map[string]string{}
	err := editFile(file.path, func(current []byte) ([]byte, error) {
		file.load(current)
		if file.unreadable {
			return nil, nil
		}
		changes, values := planFile(entries, files, file)
		if len(changes) == 0 {
			return nil, nil
		}
		edited, err := replaceTexts(current, file.texts, values)
		if err != nil {
			return nil, err
		}
		for key := range changes {
			undo[key] = entries[key]
		}
		if err := backend.Apply(ctx, changes); err != nil {
			return nil, err
		}
		maps.Copy(entries, changes)
		file.load(edited)
		if len(values) == 0 {
			return nil, nil
		}
		return edited, nil
	})
	if err != nil && len(undo) > 0 {
		// The file still has the old text; it must keep its meaning.
		for key, value := range undo {
			if value == "" {
				delete(entries, key)
			} else {
				entries[key] = value
			}
		}
		err = errors.Join(err, backend.Apply(ctx, undo))
		*file = *readConfigFile(file.path, file.space)
	}
	return err
}

type keyRename struct {
	text     int
	from, to string
}

// planFile returns the vault entries to store for file and its new strings.
func planFile(entries map[string]string, files map[string]*configFile, file *configFile) (map[string]string, map[int]string) {
	changes := map[string]string{}
	values := map[int]string{}
	for i, text := range file.texts {
		if text.secret() {
			changes[text.key] = text.value
			changes[config.SecretAddressKey(text.key)] = text.address
			values[i] = SecretReference(text.key)
		}
	}
	for _, rename := range planRenames(entries, changes, files, file) {
		// A secret keeps the address it was entered for.
		changes[rename.to] = entries[rename.from]
		if address := entries[config.SecretAddressKey(rename.from)]; address != "" || entries[config.SecretAddressKey(rename.to)] != "" {
			changes[config.SecretAddressKey(rename.to)] = address
		}
		value, ok := values[rename.text]
		if !ok {
			value = file.texts[rename.text].value
		}
		values[rename.text] = strings.ReplaceAll(value, SecretReference(rename.from), SecretReference(rename.to))
	}
	// Secrets stored before addresses were recorded get the one they are used for.
	for _, text := range file.texts {
		for _, key := range referencedKeys(text.value) {
			address := config.SecretAddressKey(key)
			if _, ok := entries[key]; ok && config.IsMCPKey(key) && entries[address] == "" && changes[address] == "" {
				changes[address] = text.address
			}
		}
	}
	if file.space != defaultSpace && entries[file.space+".file"] == "" && (len(changes) > 0 || len(file.references()) > 0) {
		changes[file.space+".file"] = file.path
	}
	return changes, values
}

func planRenames(entries, changes map[string]string, files map[string]*configFile, file *configFile) []keyRename {
	var renames []keyRename
	for i, text := range file.texts {
		for _, key := range slices.Compact(slices.Sorted(slices.Values(referencedKeys(text.value)))) {
			if _, ok := entries[key]; !ok || !config.IsMCPKey(key) || spaceFile(key) != "" {
				continue
			}
			if target := renameTarget(files, file, text, key); target != "" && target != key {
				renames = append(renames, keyRename{text: i, from: key, to: target})
			}
		}
	}
	// Never change the value behind a reference that keeps its name, nor give
	// one key two values; such a reference keeps working under the old name.
	for {
		moving := map[string]int{}
		wanted := map[string]map[string]bool{}
		for _, rename := range renames {
			moving[rename.from]++
			if wanted[rename.to] == nil {
				wanted[rename.to] = map[string]bool{}
			}
			wanted[rename.to][entries[rename.from]] = true
		}
		uses := map[string]int{}
		for _, other := range files {
			for _, text := range other.texts {
				for _, key := range slices.Compact(slices.Sorted(slices.Values(referencedKeys(text.value)))) {
					uses[key]++
				}
			}
		}
		kept := slices.DeleteFunc(slices.Clone(renames), func(rename keyRename) bool {
			value := entries[rename.from]
			if stored, ok := changes[rename.to]; ok && stored != value {
				return true
			}
			current, exists := entries[rename.to]
			return len(wanted[rename.to]) > 1 || (exists && current != value && uses[rename.to] > moving[rename.to])
		})
		if len(kept) == len(renames) {
			return renames
		}
		renames = kept
	}
}

// renameTarget returns the key text should use instead of key, or "" when key
// still belongs to a server that exists: then text shares it on purpose.
func renameTarget(files map[string]*configFile, file *configFile, text configText, key string) string {
	owner := files[keySpaceOf(key)]
	if owner != nil && owner.unreadable {
		return ""
	}
	if text.key != "" && text.reference() == key {
		if owner != nil {
			for _, other := range owner.texts {
				if other.key == key && slices.Contains(referencedKeys(other.value), key) {
					return ""
				}
			}
		}
		return text.key
	}
	_, rest, _ := strings.Cut(key, ".")
	server, name, ok := strings.Cut(rest, ".")
	if !ok || (owner != nil && owner.servers[server]) {
		return ""
	}
	return file.space + "." + config.MCPServerSegment(text.server) + "." + name
}

// dropUnused deletes the MCP keys no file references. The keys of a file whose
// content is not known stay.
func dropUnused(ctx context.Context, backend config.SecretBackend, entries map[string]string, files map[string]*configFile) error {
	unused := unusedKeys(entries, files)
	if len(unused) == 0 {
		return nil
	}
	if slices.ContainsFunc(slices.Collect(maps.Values(files)), func(file *configFile) bool { return file.missing }) {
		// Some editors remove a file for a moment while saving it.
		time.Sleep(time.Second)
	}
	for space, file := range files {
		files[space] = readConfigFile(file.path, space)
	}
	if unused = unusedKeys(entries, files); len(unused) == 0 {
		return nil
	}
	if err := backend.Apply(ctx, unused); err != nil {
		return fmt.Errorf("delete unused MCP secrets: %w", err)
	}
	logging.Log(logging.INFO_LOG_LEVEL, "deleted MCP secrets no configuration file uses", logging.LogOptions{Params: map[string]any{"count": len(unused)}})
	return nil
}

func unusedKeys(entries map[string]string, files map[string]*configFile) map[string]string {
	used := map[string]bool{}
	for space, file := range files {
		references := file.references()
		maps.Copy(used, references)
		used[space+".file"] = file.unreadable || len(references) > 0
	}
	unused := map[string]string{}
	for key := range entries {
		if secret, ok := config.SecretOfAddress(key); !config.IsMCPKey(key) || used[key] || (ok && used[secret] && entries[secret] != "") {
			continue
		}
		if file := files[keySpaceOf(key)]; file == nil || !file.unreadable {
			unused[key] = ""
		}
	}
	return unused
}

// SecretUser returns the configuration file that references key, or "".
func SecretUser(entries map[string]string, key string) string {
	for _, path := range knownFiles(entries) {
		if file := readConfigFile(path, keySpace(path)); file.references()[key] {
			return path
		}
	}
	return ""
}
