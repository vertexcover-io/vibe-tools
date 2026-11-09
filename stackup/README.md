# stackup

Start a project's dev services in one tmux session, with layouts, readiness waits and a merged, color-tagged log view.

## Install

From this folder:

```sh
GOBIN="$HOME/.local/bin" go install .
```

The binary goes to `~/.local/bin/stackup`. Make sure `~/.local/bin` is on your `PATH`. Needs `tmux`. `lnav` is optional; without it `stackup logs` streams to stdout.

## Config

Put a `stackup.yaml` in the project root (or anywhere; pass it with `-f`). It is never committed to the project.

```yaml
session: theo                    # default: config folder name
services:                        # file order = pane/tab order
  cortex:
    dir: src                     # relative to the first config file
    cmd: source venv/bin/activate && python main.py
    env: { CONFIG_FILE: configs/local.ini }
    depends_on: [db]             # waits for db's ready check
  client:
    dir: horizon/client
    cmd: npm start
  db:
    cmd: cloud-sql-proxy neo-dev-442500:us-central1:neo-horizon --port 3306
    ready: tcp://127.0.0.1:3306  # or http(s)://… (2xx = ready)
```

- Keys: `session`, `services`, and per service `dir`, `cmd`, `env`, `depends_on`, `ready`. Any other key is an error.
- `-f` repeats. Later files override earlier ones per service and per field, like docker-compose. `env` merges key by key. New services are added at the end.
- Fails on: unknown keys, empty `cmd`, unknown `depends_on`, dependency cycles, bad `ready`.
- A `depends_on` service without `ready` is not waited for.
- HTTPS ready checks skip certificate checks, so self-signed dev certs work.

## Commands

| Command | What it does |
| --- | --- |
| `stackup [-f FILE]... [-l LAYOUT]` | Start every service, one pane each, then attach. If the session already runs, just attach. |
| `stackup attach` | Attach to the running session. |
| `stackup logs [SERVICE...]` | Open the merged log, optionally only some services. |
| `stackup restart SERVICE...` | Restart only those services, in their own panes. Ctrl-C, wait up to 10s, start again. Others keep running. |
| `stackup stop` | Ctrl-C every pane, wait up to 10s, then kill the session. |

Layouts (`-l`, default `grid`):

| Layout | Result |
| --- | --- |
| `grid` | One window, tiled panes |
| `horizontal` | One window, panes side by side |
| `vertical` | One window, panes stacked |
| `tabs` | One window per service |
| `logs` | Start detached, then open the log view |

Without a terminal (for example in a script), `stackup` starts the session and does not attach.

Each pane runs `stackup _run SERVICE`. It waits for dependencies ("waiting for db…"), then runs `bash -c CMD` in `dir` with `env`, plus `FORCE_COLOR=1` and `PYTHONUNBUFFERED=1`.

## Logs

Everything lands in `.stackup/` next to the first config file. It has its own `.gitignore` (`*`), so git ignores it.

- `.stackup/logs/SERVICE.log`: one service, colors kept. Cursor moves, clear-screen and blank lines are dropped. A line rewritten with `\r` (like a progress bar) keeps only its final text.
- `.stackup/logs/all.log`: all services as `HH:MM:SS [service] line`, with a colored tag.

Logs are cleared each time the session starts. They are kept when one service restarts.

## Keys

tmux:

| Key | Action |
| --- | --- |
| `Ctrl-b d` | Detach (services keep running) |
| `Ctrl-b X` | Stop all, after a y/n prompt (only in stackup sessions) |
| `Ctrl-b o` / mouse click | Move between panes |
| `Ctrl-b z` | Zoom the current pane in or out |
| `Ctrl-b n` / `Ctrl-b p` | Next / previous window (`tabs` layout) |
| `Ctrl-b [` / mouse wheel | Scroll back; `q` leaves |
| `Ctrl-C`, then `↑`, then `Enter` | Restart the service in this pane (or run `stackup restart SERVICE`) |

lnav (`stackup logs`):

| Key | Action |
| --- | --- |
| `q` | Quit (services keep running) |
| `/` | Search; `n` / `N` next / previous hit |
| `:filter-in TEXT` / `:filter-out TEXT` | Show / hide matching lines |
| `TAB` | Open the filter list |
| `g` / `G` | Top / bottom |
| `?` | Help |

## Development

```sh
gofmt -l . && go vet ./... && go test ./... && go test -tags integration ./...
```

Integration tests need tmux. They use a private tmux socket (`STACKUP_TMUX_SOCKET`), so your own tmux server is not touched.
