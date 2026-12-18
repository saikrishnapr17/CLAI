package ui

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/fatih/color"
)

func ShowBanner(model string) {
	cyan := color.New(color.FgHiCyan)
	cyan.Println("   ██████╗██╗      █████╗ ██╗")
	cyan.Println("  ██╔════╝██║     ██╔══██╗██║")
	cyan.Println("  ██║     ██║     ███████║██║")
	cyan.Println("  ██║     ██║     ██╔══██║██║")
	cyan.Println("  ╚██████╗███████╗██║  ██║██║")
	cyan.Println("   ╚═════╝╚══════╝╚═╝  ╚═╝╚═╝")
	cyan.Printf("  Natural language terminal · local model: %s\n", model)
}

func ShowCommand(command string) {
	box(color.New(color.FgHiYellow), " Command ", command)
}

// ShowRiskyCommand draws the command in red with the reasons it is risky.
func ShowRiskyCommand(command string, reasons []string) {
	red := color.New(color.FgHiRed)
	box(red, " Risky command ", command)
	for _, r := range reasons {
		red.Printf("  ⚠ %s\n", r)
	}
}

func box(c *color.Color, title, command string) {
	lines := strings.Split(command, "\n")
	width := utf8.RuneCountInString(title) + 1
	for _, l := range lines {
		if n := utf8.RuneCountInString(l); n > width {
			width = n
		}
	}
	inner := width + 4 // two spaces padding each side
	c.Printf("┌─%s%s┐\n", title, strings.Repeat("─", inner-1-utf8.RuneCountInString(title)))
	for _, l := range lines {
		c.Printf("│  %s%s  │\n", l, strings.Repeat(" ", width-utf8.RuneCountInString(l)))
	}
	c.Printf("└%s┘\n", strings.Repeat("─", inner))
}

func ShowSuccess(message string) { color.New(color.FgGreen).Printf("✓ %s\n", message) }
func ShowError(message string)   { color.New(color.FgRed).Printf("✗ %s\n", message) }
func ShowInfo(message string)    { color.New(color.FgHiCyan).Printf("ℹ %s\n", message) }

// PromptString shows the current directory (with ~ for home) before the prompt.
func PromptString() string {
	cwd, _ := os.Getwd()
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if cwd == home {
			cwd = "~"
		} else if strings.HasPrefix(cwd, home+string(filepath.Separator)) {
			cwd = "~" + cwd[len(home):]
		}
	}
	return color.New(color.FgHiBlue).Sprint(cwd) + " " + color.New(color.FgHiCyan).Sprint("clai ❯ ")
}
