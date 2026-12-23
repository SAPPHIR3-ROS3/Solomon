package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// configText is a string inside a server of a configuration file, with its
// position so it can be replaced without touching the rest of the file.
type configText struct {
	start, end int
	value      string
	server     string
	// address is where the server is, for the secrets it uses.
	address string
	// key is the vault key the string has when it is a credential: a value of
	// env or headers, or oauth.clientSecret. Empty for any other string.
	key string
}

// secret reports whether t holds a credential in plain text. A value with
// $NAME already takes its secret from the environment and stays.
func (t configText) secret() bool {
	return t.key != "" && t.value != "" && !envToken.MatchString(t.value) && !vaultReference.MatchString(t.value) && !vault.IsPlaceholder(t.value)
}

// reference returns the key when the whole string is one reference.
func (t configText) reference() string {
	if match := vaultReference.FindStringSubmatch(t.value); match != nil && match[0] == t.value {
		return match[1]
	}
	return ""
}

// scanConfig lists the strings inside the servers of raw, disabled ones
// included. It fails when raw is not a usable configuration.
func scanConfig(raw []byte, space string) ([]configText, map[string]bool, error) {
	var document struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, nil, err
	}
	if document.Servers == nil {
		return nil, nil, errors.New("no mcpServers")
	}
	servers := map[string]bool{}
	addresses := map[string]string{}
	for name, server := range document.Servers {
		addresses[name] = rawServerAddress(server)
		servers[config.MCPServerSegment(strings.TrimSpace(name))] = true
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var texts []configText
	var walk func(path []string) error
	// env holds the variables of each server; a header with the same name gets
	// a key of its own.
	env := map[[2]string]bool{}
	headers := map[int]string{}
	walk = func(path []string) error {
		start := int(decoder.InputOffset())
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case json.Delim:
			for decoder.More() {
				name := ""
				if value == '{' {
					key, err := decoder.Token()
					if err != nil {
						return err
					}
					name, _ = key.(string)
				}
				if err := walk(append(slices.Clone(path), name)); err != nil {
					return err
				}
			}
			_, err = decoder.Token()
			return err
		case string:
			if len(path) < 3 || path[0] != "mcpServers" {
				return nil
			}
			for strings.IndexByte(" \t\r\n:,", raw[start]) >= 0 {
				start++
			}
			text := configText{start: start, end: int(decoder.InputOffset()), value: value, server: strings.TrimSpace(path[1]), address: addresses[path[1]]}
			if len(path) == 4 {
				switch section, name := path[2], path[3]; {
				case strings.EqualFold(section, "env"):
					env[[2]string{text.server, name}] = true
					text.key = config.MCPSecretKey(space, text.server, name)
				case strings.EqualFold(section, "headers"):
					headers[len(texts)] = name
					text.key = config.MCPSecretKey(space, text.server, name)
				case strings.EqualFold(section, "oauth") && strings.EqualFold(name, "clientSecret"):
					text.key = config.MCPSecretKey(space, text.server, "oauth_client_secret")
				}
			}
			texts = append(texts, text)
		}
		return nil
	}
	if err := walk(nil); err != nil {
		return nil, nil, err
	}
	for i, name := range headers {
		if env[[2]string{texts[i].server, name}] {
			texts[i].key = config.MCPSecretKey(space, texts[i].server, "header_"+name)
		}
	}
	return texts, servers, nil
}

// replaceTexts returns raw with new values for some of texts, by index.
func replaceTexts(raw []byte, texts []configText, values map[int]string) ([]byte, error) {
	var out bytes.Buffer
	position := 0
	for i, text := range texts {
		value, ok := values[i]
		if !ok {
			continue
		}
		var encoded bytes.Buffer
		encoder := json.NewEncoder(&encoded)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(value); err != nil {
			return nil, err
		}
		out.Write(raw[position:text.start])
		out.Write(bytes.TrimSpace(encoded.Bytes()))
		position = text.end
	}
	out.Write(raw[position:])
	return out.Bytes(), nil
}
