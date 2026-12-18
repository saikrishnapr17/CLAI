package executor

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

// Shell returns the user's shell, falling back to /bin/sh.
func Shell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/sh"
}

// Result describes how a command ended.
type Result struct {
	ExitCode    int
	Stderr      string // the last few KB of error output, for suggesting fixes
	Interrupted bool   // stopped with Ctrl-C
}

// Execute runs command through the user's shell (so pipes, globs, &&,
// redirects and variables all work) in the current directory. The returned
// error is non-nil if the command could not start or exited non-zero.
//
// A child process cannot change its parent's working directory, so after the
// command finishes the shell writes its final directory to a temp file and we
// chdir there. This is what makes "cd", "go to my downloads folder", etc. work.
func Execute(command string) (Result, error) {
	var res Result
	tmp, err := os.CreateTemp("", "clai-pwd-*")
	if err != nil {
		return res, err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	script := fmt.Sprintf("%s\n__clai_status=$?\npwd > %s\nexit $__clai_status", command, shellQuote(tmpPath))

	errTail := &tailBuffer{max: 4096}
	cmd := exec.Command(Shell(), "-c", script)
	cmd.Stdout = os.Stdout
	cmd.Stderr = io.MultiWriter(os.Stderr, errTail)
	cmd.Stdin = os.Stdin
	cmd.Dir, _ = os.Getwd()

	// Ctrl-C should stop the running command, not CLAI itself. The child is
	// in our process group, so it still receives SIGINT from the terminal.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGQUIT)
	defer signal.Stop(sigs)

	runErr := cmd.Run()

	if data, err := os.ReadFile(tmpPath); err == nil {
		if dir := strings.TrimSpace(string(data)); dir != "" {
			_ = os.Chdir(dir)
		}
	}

	res.Stderr = strings.TrimSpace(errTail.String())
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
			select {
			case <-sigs:
				res.Interrupted = true
			default:
			}
			if res.ExitCode == 130 || res.ExitCode < 0 {
				res.Interrupted = true
			}
			if res.Interrupted {
				return res, errors.New("interrupted")
			}
			return res, fmt.Errorf("exit status %d", res.ExitCode)
		}
		return res, runErr
	}
	return res, nil
}

// tailBuffer keeps only the last max bytes written to it.
type tailBuffer struct {
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.buf) }

// ListDir returns a short listing of dir and its immediate subfolders for
// LLM context, e.g. "docs/ (readme.txt, notes.md), main.go".
func ListDir(dir string, limit int) string {
	var out []string
	for _, name := range visible(dir, limit) {
		if strings.HasSuffix(name, "/") {
			if kids := visible(filepath.Join(dir, name), 8); len(kids) > 0 {
				name += " (" + strings.Join(kids, ", ") + ")"
			}
		}
		out = append(out, name)
	}
	return strings.Join(out, ", ")
}

func visible(dir string, limit int) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if len(names) >= limit {
			return append(names, "...")
		}
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		names = append(names, name)
	}
	return names
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
