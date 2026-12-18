package main

import "testing"

func TestIsBlocked(t *testing.T) {
	blocked := []string{
		"rm -rf /", "rm -rf ~", "ls && rm -rf ~", "sudo rm -rf /*", "rm -fr $HOME",
		"mkfs.ext4 /dev/sda1", "dd if=/dev/zero of=/dev/disk2", ":(){ :|:& };:",
		"chmod -R 777 /",
	}
	allowed := []string{
		"rm -rf /tmp/build", "rm -rf ./node_modules", "rm -rf ~/Downloads/old",
		"ls -la /", "cd ~", "dd if=a.img of=b.img",
	}
	for _, c := range blocked {
		if !isBlocked(c) {
			t.Errorf("expected blocked: %q", c)
		}
	}
	for _, c := range allowed {
		if isBlocked(c) {
			t.Errorf("expected allowed: %q", c)
		}
	}
}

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
