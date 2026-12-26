package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

const number = "(0|[1-9][0-9]*)"
const identifier = "(0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)"
const version = number + `\.` + number + `\.` + number + "(-" + identifier + "(\\." + identifier + ")*)?"

var (
	releaseTag = regexp.MustCompile("^v" + version + "$")
	atxHeading = regexp.MustCompile(`^ {0,3}(#{1,6})([ \t]+(.*)|[ \t]*)$`)
	linkStart  = regexp.MustCompile(`^ {0,3}\[([^\]]+)\]:`)
	linkRef    = regexp.MustCompile(`^ {0,3}\[([^\]]+)\]:[ \t]*(<[^<>\r\n]+>|[^<> \t\r\n]+)([ \t]+("([^"\\]|\\.)*"|'([^'\\]|\\.)*'|\(([^)\\]|\\.)*\)))?[ \t]*$`)
)

func fenceMarker(line string) (string, bool) {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return "", false
	}
	n := 1
	for n < len(t) && t[n] == t[0] {
		n++
	}
	if n < 3 {
		return "", false
	}
	return t[:n], strings.TrimSpace(t[n:]) == ""
}

// Only classify visible Markdown text; comments remain byte-for-byte in the notes.
func withoutComments(line string, inComment *bool) string {
	var visible strings.Builder
	for len(line) > 0 {
		if *inComment {
			end := strings.Index(line, "-->")
			if end < 0 {
				break
			}
			line = line[end+3:]
			*inComment = false
			continue
		}
		if strings.HasPrefix(line, "<!--") {
			line = line[4:]
			*inComment = true
			continue
		}
		if line[0] == '`' {
			n := 1
			for n < len(line) && line[n] == '`' {
				n++
			}
			end := n
			for i := n; i < len(line); {
				if line[i] != '`' {
					i++
					continue
				}
				j := i + 1
				for j < len(line) && line[j] == '`' {
					j++
				}
				if j-i == n {
					end = j
					break
				}
				i = j
			}
			visible.WriteString(line[:end])
			line = line[end:]
			continue
		}
		visible.WriteByte(line[0])
		line = line[1:]
	}
	return visible.String()
}

func heading(line string) (int, string) {
	m := atxHeading.FindStringSubmatch(line)
	if m == nil {
		return 0, ""
	}
	return len(m[1]), strings.TrimSpace(m[3])
}

func indentedCode(line string) bool {
	t := strings.TrimLeft(line, " ")
	return len(line)-len(t) >= 4 || strings.HasPrefix(t, "\t")
}

func titleContinuation(line string) bool {
	t := strings.TrimSpace(line)
	return t != "" && strings.ContainsRune("\"'(", rune(t[0]))
}

func fenceClose(line, fence string) bool {
	marker, bare := fenceMarker(line)
	return bare && marker != "" && marker[0] == fence[0] && len(marker) >= len(fence)
}

func hasNotes(section []string) bool {
	var fence string
	inComment := false
	for _, line := range section {
		if fence != "" {
			if fenceClose(line, fence) {
				fence = ""
			} else if strings.TrimSpace(line) != "" {
				return true
			}
			continue
		}
		if !inComment && indentedCode(line) {
			if strings.TrimSpace(line) != "" {
				return true
			}
			continue
		}
		visible := withoutComments(line, &inComment)
		if marker, _ := fenceMarker(visible); marker != "" {
			fence = marker
			continue
		}
		level, _ := heading(visible)
		if strings.TrimSpace(visible) != "" && level == 0 && !linkStart.MatchString(visible) {
			return true
		}
	}
	return false
}

func referenceLabel(definition string) string {
	return strings.Join(strings.Fields(strings.ToLower(linkRef.FindStringSubmatch(definition)[1])), " ")
}

func extractNotes(changelog, tag string) (string, error) {
	if len(tag) > 64 || !releaseTag.MatchString(tag) {
		return "", fmt.Errorf("invalid release tag %q", tag)
	}
	target := "[" + tag[1:] + "]"
	var section, references, referenceText []string
	sectionLinks := map[int]string{}
	lastBody := -1
	var fence string
	found, active, inComment := false, false, false
	previousRef := false
	for _, line := range strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n") {
		// The changelog only permits complete, single-line link definitions.
		if previousRef && !inComment && titleContinuation(line) {
			return "", fmt.Errorf("unsupported multiline changelog link title")
		}
		previousRef = false
		if fence != "" {
			if fenceClose(line, fence) {
				fence = ""
			}
			if active {
				lastBody = len(section)
				section = append(section, line)
			}
			continue
		}
		// Treat indented code literally, including comment delimiters in examples.
		if !inComment && indentedCode(line) {
			if active {
				if strings.TrimSpace(line) != "" {
					lastBody = len(section)
				}
				section = append(section, line)
			}
			continue
		}
		visible := withoutComments(line, &inComment)
		if marker, _ := fenceMarker(visible); marker != "" {
			fence = marker
			if active {
				lastBody = len(section)
				section = append(section, line)
			}
			continue
		}
		isRef := linkStart.MatchString(visible)
		if isRef {
			if !linkRef.MatchString(visible) {
				return "", fmt.Errorf("unsupported multiline or malformed changelog link definition")
			}
			references = append(references, visible)
			previousRef = true
		}
		if level, title := heading(visible); level == 1 || level == 2 {
			active = false
			if level != 2 || !strings.HasPrefix(title, target) {
				continue
			}
			date, ok := strings.CutPrefix(title, target+" - ")
			if _, err := time.Parse("2006-01-02", date); !ok || err != nil {
				return "", fmt.Errorf("invalid changelog heading for %s", tag)
			}
			if found {
				return "", fmt.Errorf("duplicate changelog section for %s", tag)
			}
			found, active = true, true
			continue
		}
		if active {
			if isRef {
				sectionLinks[len(section)] = visible
			} else if strings.TrimSpace(visible) != "" {
				lastBody = len(section)
				referenceText = append(referenceText, visible)
			}
			section = append(section, line)
		}
	}
	if !found {
		return "", fmt.Errorf("missing changelog section for %s", tag)
	}
	if active && fence != "" {
		return "", fmt.Errorf("unclosed code fence in changelog section for %s", tag)
	}
	if active && inComment {
		return "", fmt.Errorf("unclosed HTML comment in changelog section for %s", tag)
	}
	// Drop only trailing link definitions; keep body comments and fenced examples.
	var bodyLines []string
	retained := map[string]bool{}
	for i, line := range section {
		definition := sectionLinks[i]
		if i <= lastBody || definition == "" {
			bodyLines = append(bodyLines, line)
			if definition != "" {
				retained[referenceLabel(definition)] = true
			}
		}
	}
	section = bodyLines
	for len(section) > 0 && strings.TrimSpace(section[0]) == "" {
		section = section[1:]
	}
	for len(section) > 0 && strings.TrimSpace(section[len(section)-1]) == "" {
		section = section[:len(section)-1]
	}
	if !hasNotes(section) {
		return "", fmt.Errorf("empty changelog section for %s", tag)
	}
	body := strings.Join(section, "\n")
	// Preserve definitions conservatively when the notes use a reference from elsewhere.
	var used []string
	seen := map[string]bool{}
	foldedBody := strings.Join(strings.Fields(strings.ToLower(strings.Join(referenceText, " "))), " ")
	for _, definition := range references {
		label := referenceLabel(definition)
		if seen[label] {
			continue
		}
		seen[label] = true
		if strings.Contains(foldedBody, "["+label+"]") && !retained[label] {
			used = append(used, definition)
		}
	}
	if len(used) > 0 {
		body += "\n\n" + strings.Join(used, "\n")
	}
	return body + "\n", nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: release-notes vX.Y.Z")
		os.Exit(1)
	}
	data, err := os.ReadFile("CHANGELOG.md")
	if err == nil {
		var notes string
		notes, err = extractNotes(string(data), os.Args[1])
		if err == nil {
			_, err = fmt.Fprint(os.Stdout, notes)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
