package places

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTokens(t *testing.T) {
	got := Tokens("Go to my resume folder, please!")
	if !reflect.DeepEqual(got, []string{"resume"}) {
		t.Errorf("got %v", got)
	}
}

func TestMatch(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{
		"Documents/Job Hunt/Resumes", "Desktop/old/resume-drafts", "Desktop/projects/clai",
		"Library/Resumes", ".hidden/resume", "code/node_modules/resume",
	} {
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	x := &Index{home: home, file: filepath.Join(home, ".clai_dirs"), visits: map[string]*visit{}}
	x.scan()

	got := x.Match("go to my resume folder", home, 5)
	want := []string{
		filepath.Join(home, "Documents/Job Hunt/Resumes"),
		filepath.Join(home, "Desktop/old/resume-drafts"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}

	// Visiting a folder often moves it to the top.
	for i := 0; i < 5; i++ {
		x.Visit(want[1])
	}
	if got := x.Match("resume", home, 5); got[0] != want[1] {
		t.Errorf("frequently visited folder should rank first, got %v", got)
	}

	// Visits persist across sessions.
	y := &Index{home: home, file: x.file, visits: map[string]*visit{}}
	y.load()
	if y.visits[want[1]] == nil || y.visits[want[1]].count != 5 {
		t.Errorf("visits not saved: %+v", y.visits)
	}

	os.MkdirAll(filepath.Join(home, "Desktop/CLAI/clai/internal"), 0o755)
	x.scan()
	if got := x.Match("go to the clai folder", home, 5); !reflect.DeepEqual(got, []string{filepath.Join(home, "Desktop/CLAI"), filepath.Join(home, "Desktop/projects/clai")}) {
		t.Errorf("nested same-name folder should be dropped, got %v", got)
	}

	if got := x.Match("list files here", home, 5); len(got) != 0 {
		t.Errorf("no folder words should mean no matches, got %v", got)
	}
}
