package llm

import "testing"

func TestCleanCommand(t *testing.T) {
	cases := map[string]string{
		"ls -la":               "ls -la",
		"  ls -la\n":           "ls -la",
		"`ls -la`":             "ls -la",
		"```bash\nls -la\n```": "ls -la",
		"```\nls | wc -l\n```": "ls | wc -l",
		"$ git status":         "git status",
		"CANNOT_TRANSLATE\n":   "CANNOT_TRANSLATE",
	}
	for in, want := range cases {
		if got := CleanCommand(in); got != want {
			t.Errorf("CleanCommand(%q) = %q, want %q", in, got, want)
		}
	}
}
