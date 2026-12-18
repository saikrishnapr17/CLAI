package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecute(t *testing.T) {
	start, _ := os.Getwd()
	defer os.Chdir(start)
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	os.Chdir(dir)

	// cd persists into the parent process
	if _, err := Execute("cd sub"); err != nil {
		t.Fatal(err)
	}
	if cwd, _ := os.Getwd(); cwd != filepath.Join(dir, "sub") {
		t.Errorf("cwd = %s", cwd)
	}

	// failures report exit code and error text, and still keep the cd
	res, err := Execute("cd .. && cat missing.txt")
	if err == nil || res.ExitCode != 1 || !strings.Contains(res.Stderr, "missing.txt") || res.Interrupted {
		t.Errorf("got %+v, %v", res, err)
	}
	if cwd, _ := os.Getwd(); cwd != dir {
		t.Errorf("cwd after failure = %s", cwd)
	}

	// a quiet failure (grep finding nothing) has no error text
	res, err = Execute("echo abc | grep zzz")
	if err == nil || res.Stderr != "" {
		t.Errorf("got %+v, %v", res, err)
	}
}
