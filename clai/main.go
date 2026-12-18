package main

import (
	"errors"
	"io"
	"os"
	"regexp"
	"runtime"
	"strings"

	"github.com/joho/godotenv"

	"clai/internal/executor"
	"clai/internal/input"
	"clai/internal/llm"
	"clai/internal/ui"
)

var blockedPatterns = []*regexp.Regexp{
	// rm -rf on /, /*, ~, ~/, $HOME (but not on paths beneath them)
	regexp.MustCompile(`\brm\s+(-[a-zA-Z]+\s+)*(/|/\*|~|~/|~/\*|\$HOME/?|\$HOME/\*)(\s|;|&|\||$)`),
	regexp.MustCompile(`\bmkfs(\.\w+)?\b`),
	regexp.MustCompile(`\bdd\s+.*\bof=/dev/`),
	regexp.MustCompile(`:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;\s*:`), // fork bomb
	regexp.MustCompile(`\bchmod\s+-R\s+0?777\s+/(\s|$)`),
	regexp.MustCompile(`>\s*/dev/(sd|disk|nvme)`),
}

// A lone "cd <dir>" only moves you around, so it runs without asking.
var plainCd = regexp.MustCompile(`^cd(\s+[^;&|<>$` + "`" + `()]*)?$`)

func isBlocked(command string) bool {
	for _, p := range blockedPatterns {
		if p.MatchString(command) {
			return true
		}
	}
	return false
}

func main() {
	_ = godotenv.Load()

	home, _ := os.UserHomeDir()
	client := llm.NewClient()
	if err := client.CheckReady(); err != nil {
		ui.ShowError(err.Error())
		os.Exit(1)
	}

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
		if line == "" {
			continue
		}
		if line == "exit" || line == "quit" {
			break
		}

		// "!ls -la" runs the command as-is, skipping the LLM and confirmation.
		if strings.HasPrefix(line, "!") {
			run(strings.TrimSpace(line[1:]))
			continue
		}

		cwd, _ := os.Getwd()
		osctx := llm.OSContext{
			OS:         runtime.GOOS,
			Shell:      executor.Shell(),
			CurrentDir: cwd,
			HomeDir:    home,
			DirListing: executor.ListDir(cwd, 60),
		}

		ui.ShowInfo("Thinking...")
		command, err := client.Translate(line, llm.BuildSystemPrompt(osctx))
		if err != nil {
			ui.ShowError(err.Error())
			continue
		}

		switch command {
		case "", "CANNOT_TRANSLATE":
			ui.ShowError("Could not convert that to a shell command. Try rephrasing.")
			continue
		case "UNSAFE":
			ui.ShowError("That request was flagged as potentially unsafe.")
			continue
		}

		ui.ShowCommand(command)

		if isBlocked(command) {
			ui.ShowError("Blocked: potentially destructive command.")
			continue
		}
		if !plainCd.MatchString(command) && !input.Confirm("Run this?") {
			ui.ShowInfo("Skipped.")
			continue
		}
		run(command)
	}

	ui.ShowInfo("Goodbye.")
}

func run(command string) {
	if command == "" {
		return
	}
	if isBlocked(command) {
		ui.ShowError("Blocked: potentially destructive command.")
		return
	}
	if err := executor.Execute(command); err != nil {
		ui.ShowError("Command failed: " + err.Error())
	}
}
