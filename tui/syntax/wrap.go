package syntax

import "strings"

func nextSGR(line string) (start, end int) {
	for offset := 0; ; {
		found := strings.Index(line[offset:], "\x1b[")
		if found < 0 {
			return -1, -1
		}
		start = offset + found
		end = start + 2
		for end < len(line) && line[end] >= '0' && line[end] <= ';' {
			end++
		}
		if end < len(line) && line[end] == 'm' {
			return start, end + 1
		}
		offset = start + 2
	}
}

func RestoreWrappedStyles(lines []string) []string {
	result := make([]string, len(lines))
	active := ""
	for index, line := range lines {
		prefix := active
		for rest := line; ; {
			start, end := nextSGR(rest)
			if start < 0 {
				break
			}
			sequence := rest[start:end]
			rest = rest[end:]
			parameters := sequence[2 : len(sequence)-1]
			if parameters == "" || parameters == "0" {
				active = ""
				continue
			}
			if strings.HasPrefix(parameters, "0;") {
				active = ""
			}
			active += sequence
		}
		result[index] = prefix + line
		if active != "" {
			result[index] += "\x1b[0m"
		}
	}
	return result
}
