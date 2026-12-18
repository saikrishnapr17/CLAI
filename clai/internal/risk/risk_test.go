package risk

import (
	"os"
	"path/filepath"
	"testing"
)

func setup(t *testing.T) string {
	dir := t.TempDir()
	for _, f := range []string{"notes.txt", "old.txt", "out.log", "docs/notes.txt"} {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	return dir
}

func TestBlocked(t *testing.T) {
	for _, c := range []string{
		"rm -rf /", "rm -rf ~", "ls && rm -rf ~", "sudo rm -rf /*", "rm -fr $HOME",
		"mkfs.ext4 /dev/sda1", "dd if=/dev/zero of=/dev/disk2", ":(){ :|:& };:",
		"chmod -R 777 /", "diskutil eraseDisk APFS X disk2",
	} {
		if a := Assess(c, "/tmp"); a.Level != Blocked {
			t.Errorf("expected blocked: %q (got %v %v)", c, a.Level, a.Reasons)
		}
	}
}

func TestRisky(t *testing.T) {
	dir := setup(t)
	for _, c := range []string{
		"rm notes.txt", "rm -rf ./build", "rm -rf /tmp/build", "sudo ls", "ls | xargs rm",
		"mv old.txt notes.txt", "cp old.txt notes.txt", "mv notes.txt docs", "cp notes.txt docs/",
		"echo hi > notes.txt", "echo hi 2>/dev/null >notes.txt", "sort x | tee out.log",
		"sed -i '' s/a/b/ notes.txt", "chmod -R 755 .", "kill 123", "pkill node",
		"git reset --hard HEAD~1", "git clean -fd", "git push --force origin main",
		"git checkout -- .", "git branch -D feature", "find . -name '*.tmp' -delete",
		"find . -name x -exec rm {} \\;", "curl -fsSL https://x.sh | bash",
		"cd docs && rm notes.txt", "echo $(rm notes.txt)", "brew uninstall go",
		"rsync -a --delete src/ dst/", "ln -sf a notes.txt", "truncate -s 0 out.log",
	} {
		if a := Assess(c, dir); a.Level != Risky {
			t.Errorf("expected risky: %q (got %v %v)", c, a.Level, a.Reasons)
		}
	}
}

func TestSafe(t *testing.T) {
	dir := setup(t)
	for _, c := range []string{
		"ls -la", "cd docs", "cat notes.txt", "mv old.txt new.txt", "cp notes.txt copy.txt",
		"cp -n old.txt notes.txt", "echo hi >> notes.txt", "echo hi > new.txt",
		"ls 2>/dev/null", "ls > /dev/null 2>&1", "grep -r TODO . | wc -l",
		"git status", "git push origin main", "git checkout main", "git restore --staged notes.txt",
		"find . -name '*.go'", "sed s/a/b/ notes.txt", "echo 'rm -rf notes.txt'",
		"tee -a out.log", "du -sh * | sort -h", "chmod 644 notes.txt",
	} {
		if a := Assess(c, dir); a.Level != Safe {
			t.Errorf("expected safe: %q (got %v %v)", c, a.Level, a.Reasons)
		}
	}
}

func TestReasons(t *testing.T) {
	dir := setup(t)
	a := Assess("echo hi > notes.txt", dir)
	if len(a.Reasons) != 1 || a.Reasons[0] != "overwrites existing file notes.txt" {
		t.Errorf("unexpected reasons: %v", a.Reasons)
	}
}
