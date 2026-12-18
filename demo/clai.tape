# CLAI demo recording.
# Run from the CLAI repo root, with Ollama running:   vhs demo/clai.tape
# Produces demo/clai-demo.mp4 and demo/clai-demo.gif.
#
# Safety: the tape only ever answers "Run this?" with Enter. Commands CLAI rates
# risky need a typed "yes", which this tape never types, and blocked ones never run.
# Everything happens inside a throwaway ~/clai-demo folder that is deleted at the end.

Output demo/clai-demo.mp4
Output demo/clai-demo.gif

Require ollama
Require go

Set Shell "bash"
Set FontSize 20
Set Width 1400
Set Height 820
Set Padding 28
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set TypingSpeed 55ms
Set CursorBlink false

# ---------- setup (not recorded) ----------
Hide
Type "cd clai && go build -o /tmp/clai-demo-bin . && cd ~"
Enter
Type "rm -rf ~/clai-demo && mkdir -p ~/clai-demo/projects/orbit-tracker/src ~/clai-demo/logs && cd ~/clai-demo"
Enter
Type "head -c 48000000 /dev/zero > launch-video.mov; head -c 9000000 /dev/zero > dataset.csv; head -c 2000000 /dev/zero > logo.png; printf 'Buy milk\nShip the demo\n' > notes.txt; touch projects/orbit-tracker/src/main.go projects/orbit-tracker/README.md; for i in 1 2 3; do echo log > logs/app-$i.log; done"
Enter
# warm the model so the first answer isn't slow on camera
Type `curl -s localhost:11434/api/generate -d '{"model":"qwen2.5:7b","prompt":"hi","stream":false}' > /dev/null; clear`
Enter
Sleep 15s
Type "clear && /tmp/clai-demo-bin"
Enter
Wait@60s /clai ❯/
Show

# ---------- 1. plain English -> command, with confirmation ----------
Sleep 1.5s
Type "show the 3 biggest files here"
Sleep 500ms
Enter
Wait@90s /Run this\?|Type yes/
Sleep 1.2s
Enter
Wait@60s /^~\/clai-demo clai ❯\s*$/
Sleep 2.5s

# ---------- 2. fuzzy navigation that really changes folder ----------
Type "take me to the orbit tracker project"
Sleep 400ms
Enter
Wait@90s /orbit-tracker clai ❯\s*$|Run this\?/
Sleep 1.5s

Type "go back to clai-demo"
Sleep 400ms
Enter
Wait@90s /^~\/clai-demo clai ❯\s*$|Run this\?/
Sleep 1.5s

# ---------- 3. a failing command gets an automatic fix ----------
Type "!cat notes.md"
Sleep 600ms
Enter
Wait@90s /Run this\?|Type yes|clai ❯\s*$/
Sleep 1.5s
Enter
Wait@60s /^~\/clai-demo clai ❯\s*$/
Sleep 2.5s

# ---------- 4. risky commands need a typed "yes" (we decline) ----------
Type "delete all the log files"
Sleep 400ms
Enter
Wait@90s /Type yes|Run this\?/
Sleep 2s
Type "no"
Sleep 500ms
Enter
Wait@30s /clai ❯\s*$/
Sleep 2s

# ---------- 5. destructive commands are blocked outright ----------
Type "!mkfs.ext4 /dev/disk9"
Sleep 800ms
Enter
Wait+Screen@15s /Blocked/
Sleep 3s

Type "exit"
Enter
Sleep 1.5s

# ---------- cleanup (not recorded) ----------
Hide
Type "rm -rf ~/clai-demo /tmp/clai-demo-bin"
Enter
Sleep 500ms
