package llm

import (
	"fmt"
	"strings"
)

type OSContext struct {
	OS         string
	Shell      string
	CurrentDir string
	HomeDir    string
	DirListing string
	Matches    []string // folders elsewhere whose names match the request
}

func BuildSystemPrompt(osctx OSContext) string {
	return fmt.Sprintf(`You are a terminal assistant. Convert the user's natural language request into a single shell command.

Rules:
- Return ONLY the raw shell command. No explanation, no markdown, no backticks, no preamble.
- The command must be valid for %s using %s.
- Current directory is: %s
- Home directory is: %s
- Contents of the current directory (subfolder contents in parentheses): %s
- "cd" works and persists between requests, so use it for navigation requests ("go to", "open folder", "go back", "go up").
- Use the earlier conversation to resolve references like "that folder", "the first one", "do it again".
- If the request is already a valid shell command, return it unchanged.
- If the request is ambiguous, return the safest interpretation.
- If the request cannot be converted to a shell command, return exactly: CANNOT_TRANSLATE
- Never return commands that delete system files, format drives, or could cause irreversible system damage. Return exactly UNSAFE instead.
- Prefer concise commands. Use pipes and flags where appropriate.
%s`, osctx.OS, osctx.Shell, osctx.CurrentDir, osctx.HomeDir, orNone(osctx.DirListing), matchesSection(osctx))
}

func matchesSection(osctx OSContext) string {
	if len(osctx.Matches) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nFolders on this computer whose names match words in the request (best match first). To go to one, copy its cd command exactly:\n")
	for _, m := range osctx.Matches {
		b.WriteString("- cd " + quotePath(m) + "\n")
	}
	b.WriteString("Use this list only when the folder the user wants is not in the current directory.\n")
	return b.String()
}

func quotePath(p string) string {
	if strings.ContainsAny(p, " '\"$`\\&;()|<>*?[]#!") {
		return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
	}
	return p
}

// CleanCommand strips markdown fences, backticks and stray whitespace that
// models sometimes add despite instructions.
func CleanCommand(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		if i := strings.Index(s, "\n"); i >= 0 {
			// drop a language tag like ```bash
			if !strings.ContainsAny(s[:i], " |&;") {
				s = s[i+1:]
			}
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		s = s[1 : len(s)-1]
	}
	s = strings.TrimPrefix(s, "$ ")
	return strings.TrimSpace(s)
}

func orNone(s string) string {
	if s == "" {
		return "(empty)"
	}
	return s
}
