// Package risk decides how dangerous a shell command is before it runs.
package risk

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Level int

const (
	Safe    Level = iota // runs after a normal confirmation
	Risky                // shown in red; the user must type "yes"
	Blocked              // never runs
)

type Assessment struct {
	Level   Level
	Reasons []string
}

func (a *Assessment) flag(level Level, reason string) {
	if level > a.Level {
		a.Level = level
	}
	for _, r := range a.Reasons {
		if r == reason {
			return
		}
	}
	a.Reasons = append(a.Reasons, reason)
}

var blockedPatterns = []*regexp.Regexp{
	// rm on /, /*, ~, ~/, $HOME (but not on paths beneath them)
	regexp.MustCompile(`\brm\s+(-[a-zA-Z]+\s+)*(/|/\*|~|~/|~/\*|\$HOME/?|\$HOME/\*)(\s|;|&|\||$)`),
	regexp.MustCompile(`\bmkfs(\.\w+)?\b`),
	regexp.MustCompile(`\bdd\s+.*\bof=/dev/`),
	regexp.MustCompile(`:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;\s*:`), // fork bomb
	regexp.MustCompile(`\bchmod\s+-R\s+0?777\s+/(\s|$)`),
	regexp.MustCompile(`>\s*/dev/(sd|disk|nvme)`),
	regexp.MustCompile(`\bdiskutil\s+(erase\w*|zeroDisk|secureErase|partitionDisk)\b`),
}

var pipeToShell = regexp.MustCompile(`\b(curl|wget)\b[^|]*\|\s*(sudo\s+)?(ba|z|da)?sh\b`)

// Assess rates command. cwd is used to check whether files it would
// overwrite already exist.
func Assess(command, cwd string) Assessment {
	var a Assessment
	for _, p := range blockedPatterns {
		if p.MatchString(command) {
			a.flag(Blocked, "can destroy your system or disk")
			return a
		}
	}
	if pipeToShell.MatchString(command) {
		a.flag(Risky, "runs a script downloaded from the internet")
	}
	if strings.Contains(command, "$(") || strings.Contains(command, "`") {
		// We can't see what a substituted command expands to; check the inner text too.
		for _, inner := range substitutions(command) {
			sub := Assess(inner, cwd)
			for _, r := range sub.Reasons {
				a.flag(sub.Level, r)
			}
		}
	}
	for _, seg := range parse(command) {
		checkSegment(&a, seg, cwd)
	}
	return a
}

func checkSegment(a *Assessment, seg segment, cwd string) {
	for _, target := range seg.overwrites {
		if p := resolve(target, cwd); isFile(p) {
			a.flag(Risky, "overwrites existing file "+target)
		}
	}

	args := seg.args
	// Strip wrappers to find the real command.
	for len(args) > 0 {
		switch filepath.Base(args[0]) {
		case "sudo", "doas":
			a.flag(Risky, "runs as administrator (sudo)")
			args = skipFlags(args[1:])
			continue
		case "env", "nohup", "time", "nice", "command", "builtin", "exec":
			args = skipFlags(args[1:])
			for len(args) > 0 && strings.Contains(args[0], "=") {
				args = args[1:]
			}
			continue
		case "xargs":
			args = skipFlags(args[1:])
			continue
		}
		break
	}
	if len(args) == 0 {
		return
	}
	name, rest := filepath.Base(args[0]), args[1:]

	switch name {
	case "rm", "rmdir", "unlink", "shred", "srm", "trash":
		a.flag(Risky, "deletes files")
	case "mv", "cp", "rsync", "ditto", "install":
		if name == "rsync" && has(rest, "--delete") {
			a.flag(Risky, "deletes files at the destination")
		}
		if hasShort(rest, 'n') || has(rest, "--no-clobber") {
			return
		}
		checkCopyTarget(a, name, rest, cwd)
	case "ln":
		if hasShort(rest, 'f') {
			a.flag(Risky, "replaces existing links or files")
		}
	case "tee":
		if !hasShort(rest, 'a') && !has(rest, "--append") {
			for _, f := range positional(rest) {
				if isFile(resolve(f, cwd)) {
					a.flag(Risky, "overwrites existing file "+f)
				}
			}
		}
	case "sed":
		for _, f := range rest {
			if strings.HasPrefix(f, "-i") || strings.HasPrefix(f, "--in-place") {
				a.flag(Risky, "edits files in place")
				break
			}
		}
	case "truncate", "dd", "fdisk", "diskutil", "newfs_apfs", "newfs_hfs":
		a.flag(Risky, "can destroy data")
	case "chmod", "chown", "chgrp":
		if hasShort(rest, 'R') {
			a.flag(Risky, "changes permissions recursively")
		}
	case "kill", "killall", "pkill":
		a.flag(Risky, "stops running programs")
	case "shutdown", "reboot", "halt", "launchctl":
		a.flag(Risky, "changes system state")
	case "find":
		if has(rest, "-delete") {
			a.flag(Risky, "deletes the files it finds")
		}
		for i, r := range rest {
			if (r == "-exec" || r == "-execdir" || r == "-ok") && i+1 < len(rest) {
				checkSegment(a, segment{args: rest[i+1:]}, cwd)
			}
		}
	case "git":
		checkGit(a, rest)
	case "brew", "npm", "pip", "pip3", "gem", "cargo":
		if has(rest, "uninstall") || has(rest, "remove") {
			a.flag(Risky, "uninstalls software")
		}
	case "crontab":
		if hasShort(rest, 'r') {
			a.flag(Risky, "deletes your crontab")
		}
	}
}

func checkGit(a *Assessment, args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		return
	}
	switch pos[0] {
	case "reset":
		if has(args, "--hard") {
			a.flag(Risky, "discards uncommitted changes (git reset --hard)")
		}
	case "clean":
		if hasShort(args[1:], 'f') || has(args, "--force") {
			a.flag(Risky, "deletes untracked files (git clean)")
		}
	case "push":
		if hasShort(args[1:], 'f') || has(args, "--force") || has(args, "--force-with-lease") || has(args, "--delete") {
			a.flag(Risky, "rewrites or deletes history on the remote")
		}
	case "checkout", "restore":
		if pos[0] == "restore" && !has(args, "--staged") || pos[0] == "checkout" && (has(args, "--") || has(args, ".")) {
			a.flag(Risky, "discards uncommitted changes")
		}
	case "branch":
		if has(args, "-D") || has(args, "--delete") || has(args, "-d") {
			a.flag(Risky, "deletes a branch")
		}
	case "stash":
		if has(args, "drop") || has(args, "clear") {
			a.flag(Risky, "deletes stashed changes")
		}
	case "rebase", "filter-branch":
		a.flag(Risky, "rewrites git history")
	}
}

// checkCopyTarget flags mv/cp when the destination already exists.
func checkCopyTarget(a *Assessment, name string, args []string, cwd string) {
	pos := positional(args)
	if len(pos) < 2 {
		return
	}
	dest, srcs := pos[len(pos)-1], pos[:len(pos)-1]
	dp := resolve(dest, cwd)
	if isDir(dp) {
		for _, s := range srcs {
			if strings.ContainsAny(s, "*?[") {
				continue
			}
			if p := filepath.Join(dp, filepath.Base(resolve(s, cwd))); exists(p) {
				a.flag(Risky, fmt.Sprintf("replaces existing %s", filepath.Join(dest, filepath.Base(s))))
			}
		}
		return
	}
	if exists(dp) {
		a.flag(Risky, "overwrites existing file "+dest)
	}
}

// --- shell parsing --------------------------------------------------------

type segment struct {
	args       []string
	overwrites []string // targets of > redirections (not >>)
}

// parse splits a command line into simple commands at ; & | && || and
// newlines, honoring quotes, and pulls out redirections.
func parse(command string) []segment {
	var (
		segs            []segment
		cur             segment
		tok             strings.Builder
		inTok           bool
		single, double  bool
		pendingRedirect string // ">" or ">>" or "<" awaiting its target
		depth           int    // inside $( ... ) or ( ... )
	)
	flushTok := func() {
		if !inTok {
			return
		}
		t := tok.String()
		tok.Reset()
		inTok = false
		switch pendingRedirect {
		case ">":
			if t != "/dev/null" && !strings.HasPrefix(t, "/dev/") {
				cur.overwrites = append(cur.overwrites, t)
			}
			pendingRedirect = ""
			return
		case ">>", "<":
			pendingRedirect = ""
			return
		}
		cur.args = append(cur.args, t)
	}
	endSeg := func() {
		flushTok()
		pendingRedirect = ""
		if len(cur.args) > 0 || len(cur.overwrites) > 0 {
			segs = append(segs, cur)
		}
		cur = segment{}
	}

	rs := []rune(command)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case single:
			if r == '\'' {
				single = false
			} else {
				tok.WriteRune(r)
			}
			continue
		case double:
			if r == '"' {
				double = false
			} else if r == '\\' && i+1 < len(rs) {
				i++
				tok.WriteRune(rs[i])
			} else {
				tok.WriteRune(r)
			}
			continue
		}
		switch r {
		case '\'':
			single, inTok = true, true
		case '"':
			double, inTok = true, true
		case '\\':
			if i+1 < len(rs) {
				i++
				tok.WriteRune(rs[i])
				inTok = true
			}
		case ' ', '\t':
			flushTok()
		case '(':
			depth++
			endSeg()
		case ')':
			if depth > 0 {
				depth--
			}
			endSeg()
		case ';', '\n', '|':
			endSeg()
		case '&':
			if i+1 < len(rs) && rs[i+1] == '>' { // &> file
				tok.Reset()
				inTok = false
				continue
			}
			endSeg()
		case '>', '<':
			// a bare fd number like the 2 in 2> is part of the operator
			if inTok && isDigits(tok.String()) {
				tok.Reset()
				inTok = false
			}
			flushTok()
			op := string(r)
			if r == '>' && i+1 < len(rs) && rs[i+1] == '>' {
				op = ">>"
				i++
			} else if r == '>' && i+1 < len(rs) && rs[i+1] == '|' {
				i++
			}
			// >&2 or <&0 duplicate a descriptor; no file involved
			if i+1 < len(rs) && rs[i+1] == '&' {
				i++
				for i+1 < len(rs) && (isDigit(rs[i+1]) || rs[i+1] == '-') {
					i++
				}
				continue
			}
			pendingRedirect = op
		default:
			tok.WriteRune(r)
			inTok = true
		}
	}
	endSeg()
	return segs
}

var substitutionRe = regexp.MustCompile("\\$\\(([^()]*)\\)|`([^`]*)`")

func substitutions(command string) []string {
	var out []string
	for _, m := range substitutionRe.FindAllStringSubmatch(command, -1) {
		out = append(out, m[1]+m[2])
	}
	return out
}

// --- helpers --------------------------------------------------------------

func positional(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") || a == "-" {
			out = append(out, a)
		}
	}
	return out
}

func skipFlags(args []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		args = args[1:]
	}
	return args
}

func has(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// hasShort reports whether a short flag letter appears, e.g. 'f' in -rf.
func hasShort(args []string, c byte) bool {
	for _, a := range args {
		if len(a) > 1 && a[0] == '-' && a[1] != '-' && strings.IndexByte(a[1:], c) >= 0 {
			return true
		}
	}
	return false
}

func resolve(p, cwd string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "$HOME") {
		if home, err := os.UserHomeDir(); err == nil {
			p = strings.TrimPrefix(strings.TrimPrefix(p, "$HOME"), "~")
			p = home + p
		}
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	return p
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }
func isFile(p string) bool { fi, err := os.Stat(p); return err == nil && !fi.IsDir() }
func isDir(p string) bool  { fi, err := os.Stat(p); return err == nil && fi.IsDir() }
func isDigit(r rune) bool  { return r >= '0' && r <= '9' }

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !isDigit(r) {
			return false
		}
	}
	return true
}
