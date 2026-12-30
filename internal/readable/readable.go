package readable

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

var ErrEncoded = errors.New("the command carries an encoded PowerShell script that cannot be decoded, so the user could not read what they approve: write the script in clear text, and use sdk.SSH for remote hosts")

const (
	encodedCommand = "encodedcommand"
	maxNesting     = 4
)

var (
	powershellPattern = regexp.MustCompile(`(?i)(?:^|[^\w.-])(?:powershell|pwsh)(?:\.exe)?["']?(?:\s|$)`)
	parameterPattern  = regexp.MustCompile(`^[-/\x{2013}\x{2014}\x{2015}]{1,2}([A-Za-z]+)(?::(.*))?$`)
	wordPattern       = regexp.MustCompile(`[;|&\n]|[^\s;|&]+`)
)

func Visible(text string) string {
	var out strings.Builder
	for _, char := range text {
		if char == '\n' || char == '\t' || unicode.IsPrint(char) {
			out.WriteRune(char)
			continue
		}
		fmt.Fprintf(&out, `\u{%x}`, char)
	}
	return out.String()
}

func Command(command string) (string, error) {
	return reveal(command, 0)
}

func reveal(command string, depth int) (string, error) {
	if depth > maxNesting {
		return "", ErrEncoded
	}
	var out strings.Builder
	end := 0
	for {
		found := powershellPattern.FindStringIndex(command[end:])
		if found == nil {
			break
		}
		from := end + found[1]
		start, stop, payload, encoded := encodedArgument(command[from:])
		if !encoded {
			out.WriteString(command[end:from])
			end = from
			continue
		}
		script, err := decode(payload)
		if err != nil {
			return "", err
		}
		if script, err = reveal(script, depth+1); err != nil {
			return "", err
		}
		out.WriteString(command[end:from+start] + "[decoded: " + Visible(script) + "]")
		end = from + stop
	}
	out.WriteString(command[end:])
	return out.String(), nil
}

func encodedArgument(arguments string) (start, stop int, payload string, found bool) {
	pending := false
	for _, word := range wordPattern.FindAllStringIndex(arguments, -1) {
		text := arguments[word[0]:word[1]]
		if strings.Contains(";|&\n", text) {
			return 0, 0, "", pending
		}
		if pending {
			return word[0], word[1], text, true
		}
		match := parameterPattern.FindStringSubmatch(strings.Trim(text, "\"'`\\"))
		if match == nil {
			continue
		}
		name := strings.ToLower(match[1])
		if name == "ec" || strings.HasPrefix(encodedCommand, name) {
			if match[2] != "" {
				return word[0], word[1], match[2], true
			}
			pending = true
		} else if strings.HasPrefix("command", name) || strings.HasPrefix("file", name) {
			return 0, 0, "", false
		}
	}
	return 0, 0, "", pending
}

func decode(payload string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(strings.Trim(payload, "\"'`\\"))
	if err != nil || len(data) == 0 || len(data)%2 != 0 {
		return "", ErrEncoded
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[2*i:])
	}
	script := string(utf16.Decode(units))
	if strings.ContainsRune(script, utf8.RuneError) {
		return "", ErrEncoded
	}
	return script, nil
}
