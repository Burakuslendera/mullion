package logsafe

import "strings"

// What a filesystem path becomes in a log line, split from logsafe.go, which
// owns what a message becomes. The two meet at Message: it reduces the parts of
// a message that are not http(s) URLs through the span and token passes below,
// and those passes are the reason a URL needed routing around them in the first
// place - the drive-letter rule matches inside "https://" and the UNC rule
// matches the "//" after it (decisions/0025, 0028).

func FileName(path string) string {
	name := strings.TrimSpace(StripControl(path))
	name = strings.Trim(name, `"'`)
	name = strings.TrimRight(name, `\/`)
	if index := strings.LastIndexAny(name, `\/`); index >= 0 {
		name = name[index+1:]
	}
	if name == "." || name == "" {
		return "unknown"
	}
	return name
}

func sanitizeToken(token string) string {
	// Locate the trailing punctuation boundary with one backward scan, then
	// slice the suffix once. Prepending or rebuilding the suffix inside this
	// loop makes a frontend-controlled punctuation run quadratic: the 64 KiB
	// regression behind decision 0035 copied roughly 2 GiB.
	suffixStart := len(token)
	for suffixStart > 0 {
		last := token[suffixStart-1]
		if last != ':' && last != ';' && last != ',' && last != '.' {
			break
		}
		suffixStart--
	}
	core := token[:suffixStart]
	suffix := token[suffixStart:]
	if strings.ContainsAny(core, `/\`) {
		core = FileName(core)
	}
	if core == "" {
		core = "unknown"
	}
	return core + suffix
}

// joinSpaceSplitPathTokens re-joins a relative path that strings.Fields split
// on spaces inside a component. Absolute paths are already collapsed by
// sanitizePathSpans before Fields runs; without this join, a Fields split
// leaves a parent-directory fragment as its own token and sanitizeToken
// cannot see the rest of the path (issue #147).
func joinSpaceSplitPathTokens(parts []string) []string {
	if len(parts) < 2 {
		return parts
	}
	hasSep := func(value string) bool {
		return strings.ContainsAny(value, `/\`)
	}
	out := make([]string, 0, len(parts))
	for index := 0; index < len(parts); {
		if !hasSep(parts[index]) {
			out = append(out, parts[index])
			index++
			continue
		}
		// A path run begins only at a separator-bearing token. Absorb later
		// separator tokens and bare tokens that sit between them (spaces
		// inside a relative component). Do not pull a preceding bare word
		// into the run: that would collapse verbs such as "read" onto
		// "relative/path.txt". Trailing bare tokens after the last separator
		// stay separate so prose after a path is not swallowed; Join puts
		// filename spaces back. A bare parent fragment with no separator of
		// its own is reduced at the versionFrom boundary for replace paths.
		end := index + 1
		for end < len(parts) {
			if hasSep(parts[end]) {
				end++
				continue
			}
			if end+1 < len(parts) && hasSep(parts[end+1]) {
				end++
				continue
			}
			break
		}
		out = append(out, strings.Join(parts[index:end], " "))
		index = end
	}
	return out
}

func sanitizePathSpans(message string) string {
	var builder strings.Builder
	builder.Grow(len(message))
	for index := 0; index < len(message); {
		if !isPathStart(message, index) {
			builder.WriteByte(message[index])
			index++
			continue
		}

		end := pathSpanEnd(message, index)
		builder.WriteString(FileName(message[index:end]))
		index = end
	}
	return builder.String()
}

func pathSpanEnd(message string, start int) int {
	for index := start; index < len(message); index++ {
		// Only the double quote terminates a path span. The apostrophe is a
		// valid character in Windows user and folder names (O'Brien, D'Angelo,
		// Team's Files), so treating it as a terminator would cut the span early
		// and leak the trailing directory/user segments.
		if message[index] == '"' {
			return index
		}
		if message[index] == ':' && index > start+1 {
			if index+1 == len(message) || message[index+1] == ' ' || message[index+1] == '\t' {
				return index
			}
		}
	}
	return len(message)
}

func isPathStart(message string, index int) bool {
	if index+2 < len(message) && isASCIIAlpha(message[index]) && message[index+1] == ':' && isPathSeparator(message[index+2]) {
		return true
	}
	return index+1 < len(message) && isPathSeparator(message[index]) && isPathSeparator(message[index+1])
}

func isPathSeparator(value byte) bool {
	return value == '\\' || value == '/'
}

func isASCIIAlpha(value byte) bool {
	return (value >= 'A' && value <= 'Z') || (value >= 'a' && value <= 'z')
}
