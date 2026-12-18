package main

import (
	"os"
	"testing"
)

func TestPlainCd(t *testing.T) {
	for _, c := range []string{"cd", "cd ..", "cd src/", "cd ~/Desktop", `cd "My Folder"`} {
		if !plainCd.MatchString(c) {
			t.Errorf("expected auto-run: %q", c)
		}
	}
	for _, c := range []string{"cd .. && rm x", "cd $(evil)", "cd a; ls", "cd x | y", "ls"} {
		if plainCd.MatchString(c) {
			t.Errorf("expected confirmation: %q", c)
		}
	}
}

func TestSuggestNames(t *testing.T) {
	dir := t.TempDir()
	start, _ := os.Getwd()
	defer os.Chdir(start)
	os.Chdir(dir)
	os.MkdirAll("docs", 0o755)
	for _, f := range []string{"docs/readme.txt", "docs/other.go", "notes.txt"} {
		os.WriteFile(f, nil, 0o644)
	}
	cases := map[string]string{
		"cat: docs/readme.md: No such file or directory": "docs/readme.md does not exist, but these do: docs/readme.txt",
		"zsh:1: no such file or directory: note.txt":     "note.txt does not exist, but these do: notes.txt",
		"cat: zzz.txt: No such file or directory":        "",
		"ls: something else went wrong":                  "",
	}
	for in, want := range cases {
		if got := suggestNames(in); got != want {
			t.Errorf("suggestNames(%q) = %q, want %q", in, got, want)
		}
	}
}
