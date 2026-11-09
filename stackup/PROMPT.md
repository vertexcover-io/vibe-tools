# Prompts

Model: Claude Opus 5.5 (`claude-opus-5-5`) in Claude Code.

## 1. Build the tool

```
Build `stackup`: a small Go CLI that starts a project's dev services in one tmux session, with layouts, readiness waits and a merged, color-tagged log view. It's a personal tool: it lives in ~/Projects/stackup and installs to ~/go/bin with `go install .`. It is never added to project repos.

Rules: Go 1.27, TDD, flat package main, the only dependency is gopkg.in/yaml.v3, stdlib `flag`, small pure functions, early returns, no needless comments. Done = gofmt, go vet, go test ./... and go test -tags integration ./... all pass.

## Config (stackup.yaml, `-f` repeatable; later files override per service/field, like docker-compose)
session: theo                    # default: config folder name
services:                        # file order = pane/tab order
  cortex:
    dir: src
    cmd: source venv/bin/activate && python main.py
    env: { CONFIG_FILE: configs/local.ini }
    depends_on: [db]
  client:
    dir: horizon/client
    cmd: npm start
  db:
    cmd: cloud-sql-proxy neo-dev-442500:us-central1:neo-horizon --port 3306
    ready: tcp://127.0.0.1:3306  # or http(s)://… (2xx = ready)

`dir` is relative to the first config file. Fail clearly on unknown keys, an empty cmd, an unknown depends_on, a dependency cycle, or a bad `ready`.

## Commands
- `stackup [-f FILE]... [-l grid|tabs|horizontal|vertical|logs]`
  - Starts every service in tmux, one pane each.
  - Layouts: grid = tiled, horizontal = side-by-side, vertical = stacked, tabs = one window per service, logs = run detached and open the log view.
  - If the session is already running, just attach.
  - Target panes by pane ID, not index.
  - Set mouse on, show pane titles, and put a status hint "Ctrl-b d: detach · Ctrl-b X: stop all".
  - `Ctrl-b X` asks for confirmation, then runs `stackup stop`. Guard the binding to this session only.
- `stackup attach`
- `stackup logs [SERVICE...]`
- `stackup stop`
  - Ctrl-C every pane, wait up to 10s for the processes to exit, then kill the session.
  - Never kill-server.

## How each service runs
Each pane runs the hidden command `stackup _run SERVICE`, so Ctrl-C then up-arrow and Enter restarts one service. It:
1. Waits for each `depends_on` service's `ready` check, printing "waiting for db…".
2. Runs `bash -c CMD` in `dir`, with `env` added, plus FORCE_COLOR=1 and PYTHONUNBUFFERED=1.
3. Writes each output line to three places:
   - the pane, raw
   - .stackup/logs/SERVICE.log, with \r, cursor and clear-screen codes stripped, colors kept, and blank lines dropped
   - .stackup/logs/all.log, as `HH:MM:SS [service] line` with a colored tag
4. Writes `.stackup/.gitignore` containing `*`.

## Tests
- Unit:
  - config parse/merge/order/validation and cycle detection
  - TCP and HTTP ready checks (net.Listen, httptest)
  - the line sanitizer and the all.log format
  - the tmux commands each layout builds (tmux behind a small interface with a recording fake)
  - the log filter
- Integration (`//go:build integration`, skip without tmux):
  - fake echo/sleep services in a unique session name per test
  - check panes/windows per layout, all.log contents, that depends_on waits for the port, and that stop leaves no session
  - clean up only your own sessions

Add a short README covering install, the config, the commands, and the tmux and lnav keys. Report back with the test output and anything not verified.
```

## 2. Move into vibe-tools

```
why outside vibe-tools?
```

```
2, install rule -> i think better to install to .local/bin rather thabt go/bin or something
```

Moved the tool into `vibe-tools/stackup/`, renamed `main.go` to `stackup.go`, added the AI-generated headers, and changed the install target to `~/.local/bin`.

## 3. Restart one service

```
add support for restarting single service
```

Added `stackup restart SERVICE...`: finds the service's pane (tagged with a `@stackup_service` pane option), sends Ctrl-C, waits up to 10s for it to exit, then types the run command again. Refuses to type into a service that did not stop.
