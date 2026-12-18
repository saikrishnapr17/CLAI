# CLAI: natural language terminal

Type plain English, and CLAI turns it into a shell command using a **local model running in Ollama**, then runs it. No API key, and nothing leaves your machine.

## Features
- The prompt shows your current folder, e.g. `~/projects clai ❯`.
- **Navigation works**: `go into src`, `go back up`, `take me to my downloads` really change directory and stay there. A plain `cd` runs right away; every other command asks first (Enter = yes).
- Runs through your shell, so pipes, globs, `&&`, redirects and `$VARS` all work.
- Sees the current folder and its subfolders, and remembers your last few requests, so "show the readme in docs" or "go into that folder" resolve correctly.
- Start a line with `!` to run a command directly, e.g. `!git status`.
- Ctrl-C stops the running command, not CLAI. Ctrl-D or `exit` quits.
- Blocks destructive commands (`rm -rf /` or `~`, `mkfs`, `dd` to a device, fork bombs).

## Requirements
- Go 1.22+ (`brew install go`)
- [Ollama](https://ollama.com) with a model pulled: `ollama pull qwen2.5:7b`

## Build & run
```bash
cd clai
go build -o clai .
./clai
```
To use it from anywhere: `go install .` and put `~/go/bin` on your `PATH`.

## Configuration (optional)
Set these as environment variables, or in a `.env` file in the folder you launch from (see `clai/.env.example`):

| Variable | Default | |
|---|---|---|
| `CLAI_MODEL` | `qwen2.5:7b` | any model from `ollama list` |
| `CLAI_BASE_URL` | `http://localhost:11434/v1` | any OpenAI-compatible server (LM Studio, llama.cpp…) |
| `CLAI_API_KEY` | none | only if your server needs one |

## Example
```
~/Desktop clai ❯ go into the IMPORTANT folder
~/Desktop/IMPORTANT clai ❯ show the 5 biggest files here
~/Desktop/IMPORTANT clai ❯ go back home
```

## Files
- [clai/main.go](clai/main.go): REPL loop and safety checks (tests in `main_test.go`)
- [clai/internal/llm/client.go](clai/internal/llm/client.go): local model client with short conversation memory
- [clai/internal/llm/prompt.go](clai/internal/llm/prompt.go): system prompt and output cleanup
- [clai/internal/executor/run.go](clai/internal/executor/run.go): runs commands in your shell and keeps the directory in sync
- [clai/internal/input/reader.go](clai/internal/input/reader.go): terminal input
- [clai/internal/ui/display.go](clai/internal/ui/display.go): colored terminal UI
