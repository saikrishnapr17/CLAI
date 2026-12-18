package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/joho/godotenv"

	"clai/internal/executor"
	"clai/internal/input"
	"clai/internal/llm"
	"clai/internal/places"
	"clai/internal/risk"
	"clai/internal/ui"
)

// How many times in a row to ask the model to fix a failed command.
const maxFixes = 2

// A lone "cd <dir>" only moves you around, so it runs without asking.
var plainCd = regexp.MustCompile(`^cd(\s+[^;&|<>$` + "`" + `()]*)?$`)

type app struct {
	client *llm.Client
	places *places.Index
	home   string
}

func main() {
	_ = godotenv.Load()

	home, _ := os.UserHomeDir()
	client := llm.NewClient()
	if err := client.CheckReady(); err != nil {
		ui.ShowError(err.Error())
		os.Exit(1)
	}
	a := &app{client: client, places: places.New(home), home: home}

	ui.ShowBanner(client.Model)
	ui.ShowInfo("Type what you want in plain English. Prefix with ! to run a command directly. 'exit' to quit.")

	for {
		line, err := input.ReadInput(ui.PromptString())
		if err != nil {
			if !errors.Is(err, io.EOF) {
				ui.ShowError("Failed to read input: " + err.Error())
			}
			break
		}
		switch {
		case line == "":
		case line == "exit" || line == "quit":
			ui.ShowInfo("Goodbye.")
			return
		case strings.HasPrefix(line, "!"):
			// "!ls -la" runs the command as you typed it, skipping the model.
			a.runWithFixes(strings.TrimSpace(line[1:]), true)
		default:
			a.handleRequest(line)
		}
	}
	ui.ShowInfo("Goodbye.")
}

func (a *app) systemPrompt(request string) string {
	cwd, _ := os.Getwd()
	return llm.BuildSystemPrompt(llm.OSContext{
		OS:         runtime.GOOS,
		Shell:      executor.Shell(),
		CurrentDir: cwd,
		HomeDir:    a.home,
		DirListing: executor.ListDir(cwd, 60),
		Matches:    a.places.Match(request, cwd, 8),
	})
}

func (a *app) handleRequest(request string) {
	ui.ShowInfo("Thinking...")
	command, err := a.client.Translate(request, a.systemPrompt(request))
	if err != nil {
		ui.ShowError(err.Error())
		return
	}
	if !usable(command) {
		return
	}
	a.runWithFixes(command, false)
}

// runWithFixes confirms and runs command. If it fails with an error message,
// the model is shown the error and asked for a fix, up to maxFixes times.
// typed is true when the user wrote the command themselves with "!".
func (a *app) runWithFixes(command string, typed bool) {
	for attempt := 0; ; attempt++ {
		if command == "" || !a.confirm(command, typed && attempt == 0) {
			return
		}
		before, _ := os.Getwd()
		res, err := executor.Execute(command)
		if after, _ := os.Getwd(); after != before {
			a.places.Visit(after)
		}
		if err == nil {
			return
		}
		if res.Interrupted {
			ui.ShowInfo("Stopped.")
			return
		}
		ui.ShowError("Command failed: " + err.Error())
		// No error text usually means "nothing found" (grep, test, diff), not a mistake.
		if res.Stderr == "" || attempt >= maxFixes {
			return
		}

		ui.ShowInfo("Asking the model for a fix...")
		// Folder matches only help when a cd failed; otherwise they distract.
		matchFrom := ""
		if strings.HasPrefix(command, "cd ") {
			matchFrom = command
		}
		hint := suggestNames(res.Stderr)
		fixed, ferr := a.client.Fix(command, res.ExitCode, res.Stderr, hint, a.systemPrompt(matchFrom))
		if ferr != nil {
			ui.ShowError(ferr.Error())
			return
		}
		if fixed == "CANNOT_TRANSLATE" || fixed == "" || fixed == command {
			ui.ShowInfo("No fix suggested.")
			return
		}
		if fixed == "UNSAFE" {
			ui.ShowError("The suggested fix was flagged as unsafe.")
			return
		}
		ui.ShowInfo("Suggested fix:")
		command = fixed
	}
}

// confirm shows command with its risk rating and asks whether to run it.
// Blocked commands never run. Risky ones need a typed "yes", unless the
// user typed the command themselves. Plain cd runs straight away.
func (a *app) confirm(command string, typed bool) bool {
	cwd, _ := os.Getwd()
	assessment := risk.Assess(command, cwd)

	switch assessment.Level {
	case risk.Blocked:
		ui.ShowRiskyCommand(command, assessment.Reasons)
		ui.ShowError("Blocked: this command could cause irreversible damage.")
		return false
	case risk.Risky:
		if typed {
			return true
		}
		ui.ShowRiskyCommand(command, assessment.Reasons)
		if !input.ConfirmTyped("This command is risky.") {
			ui.ShowInfo("Skipped.")
			return false
		}
		return true
	}

	if typed {
		return true
	}
	ui.ShowCommand(command)
	if plainCd.MatchString(command) {
		return true
	}
	if !input.Confirm("Run this?") {
		ui.ShowInfo("Skipped.")
		return false
	}
	return true
}

func usable(command string) bool {
	switch command {
	case "", "CANNOT_TRANSLATE":
		ui.ShowError("Could not convert that to a shell command. Try rephrasing.")
		return false
	case "UNSAFE":
		ui.ShowError("That request was flagged as potentially unsafe.")
		return false
	}
	return true
}

var missingPaths = []*regexp.Regexp{
	regexp.MustCompile(`(?i)no such file or directory: ([^\s'"]+)`),  // zsh: "...: no such file or directory: x"
	regexp.MustCompile(`(?i)([^\s:'"]+): no such file or directory`), // cat, ls, bash: "x: No such file..."
}

// suggestNames looks for files that resemble a missing path mentioned in an
// error, e.g. readme.txt for readme.md, so a small model doesn't have to guess.
func suggestNames(stderr string) string {
	var hints []string
	cwd, _ := os.Getwd()
	seen := map[string]bool{}
	var found []string
	for _, re := range missingPaths {
		for _, m := range re.FindAllStringSubmatch(stderr, 3) {
			if p := m[1]; !seen[p] && !isDigits(p) && p != "cd" {
				seen[p] = true
				found = append(found, p)
			}
		}
	}
	for _, missing := range found {
		dir, base := filepath.Split(missing)
		look := dir
		if !filepath.IsAbs(look) {
			look = filepath.Join(cwd, dir)
		}
		entries, err := os.ReadDir(look)
		if err != nil {
			continue
		}
		var close []string
		for _, e := range entries {
			if similar(base, e.Name()) {
				close = append(close, dir+e.Name())
			}
		}
		if len(close) > 0 && len(close) <= 5 {
			hints = append(hints, missing+" does not exist, but these do: "+strings.Join(close, ", "))
		}
	}
	return strings.Join(hints, "\n")
}

func similar(want, have string) bool {
	w, h := strings.ToLower(want), strings.ToLower(have)
	if w == h {
		return false
	}
	stem := func(s string) string { return strings.TrimSuffix(s, filepath.Ext(s)) }
	if stem(w) != "" && stem(w) == stem(h) {
		return true
	}
	return editDistance(w, h) <= 2
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}
