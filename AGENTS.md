# Conventions for ai-experiments

This repo is a flat collection of small utilities — Python, Bash and Go scripts, HTML/JS pages — built entirely via prompts, skills, and coding agents. Every line of code and text was written by an LLM.

Inspired by [simonw/tools](https://github.com/simonw/tools) and [vertexcover-io/research](https://github.com/vertexcover-io/research).

## Folder layout

- One folder per tool, at the repo root (no language-based subdirectories).
- Folder name: kebab-case, descriptive of what the tool does (e.g. `csv-to-json`, `color-picker`).
- The main script inside the folder shares the same name as the folder, with the language extension (e.g. `csv-to-json/csv-to-json.py`).
- Do not name scripts `main.py` or `index.html` — the script name should reflect the tool itself.

## Required files per tool

Each tool folder must contain:

- `README.md` — what the tool does and how to run it. Keep it short.
- `PROMPT.md` — the prompt(s) used to generate the tool, plus the model/agent used. Capture iterations if the tool went through multiple prompt revisions.
- The script itself.

## AI-generated attribution header

Every script in this repo MUST start with a short comment declaring it is AI-generated and pointing readers to the prompt log. This goes at the very top of the file (after the shebang for executables, after `<!DOCTYPE html>` for HTML).

Use the comment syntax appropriate to the language:

- **Python / Bash / shell:**
  ```
  # AI-generated. See PROMPT.md for the prompts and model used.
  ```
- **HTML:**
  ```html
  <!-- AI-generated. See PROMPT.md for the prompts and model used. -->
  ```
- **JS / CSS (if a tool ever has standalone files):**
  ```
  /* AI-generated. See PROMPT.md for the prompts and model used. */
  ```
- **Go:** `// AI-generated. See PROMPT.md for the prompts and model used.` then a blank line. If the file has a `//go:build` line, the header goes above it.

The reference is to the sibling `PROMPT.md` in the same tool folder — no path prefix needed.

For Python tools the line goes **above** the PEP 723 `# /// script` block so the inline metadata stays contiguous.

## Python tools

- Standalone scripts using [`uv run`](https://docs.astral.sh/uv/guides/scripts/) with [PEP 723 inline metadata](https://peps.python.org/pep-0723/) — no `requirements.txt`, no venv.
- Use type hints on all functions.

Example header:

```python
# /// script
# requires-python = ">=3.11"
# dependencies = ["httpx", "rich"]
# ///
```

## HTML tools

- Single-file `.html` with inline CSS and JS — runnable by opening directly in a browser.
- Vanilla JS only — no frameworks, no build steps, no bundlers. CDN imports are fine for single libraries when truly needed.

## Bash tools

- Start with `#!/usr/bin/env bash` and `set -euo pipefail`.

## Go tools

- One Go module per tool folder (`go.mod` inside it), `package main`, no subpackages.
- The main file is named after the folder (e.g. `stackup/stackup.go`). Other files can split by job (`config.go`, `tmux.go`). Tests sit next to them as `*_test.go`.
- Prefer the standard library. Keep dependencies few.
- Install with `GOBIN="$HOME/.local/bin" go install .` from the tool folder.
- Before calling it done: `gofmt -l .` prints nothing, and `go vet ./...` and `go test ./...` pass.

## Top-level README

The top-level `README.md` is auto-generated and lists every tool with a short summary. Do not edit the generated section by hand — edit the tool's own `README.md` instead.

## Commit conventions

- One commit per tool addition.
- The commit MUST include the tool's `PROMPT.md` alongside the script and `README.md`. The prompt is part of the artifact.
- Commit message format: `add <tool-name>: <one-line description>`.
