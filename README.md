# dagu-tui

A small terminal interface for basic [Dagu](https://dagu.cloud/) workflow orchestration. It targets the locally installed Dagu 2.8 API and uses Bubble Tea.

## Features

- List and filter workflows with status, schedule, last run, and duration.
- View the 25 most recent runs and step errors.
- Start workflows with their declared parameters and defaults.
- Stop active runs after confirmation.
- Retry a failed run, or retry a failed step from the details screen.
- Follow combined or per-step logs.
- Keep the last successful data visible if the server becomes unavailable.

Workflow and schedule editing, multiple server profiles, mouse input, and administrative screens are intentionally out of scope.

## Install

```sh
go install github.com/nahiyan/dagu-tui/cmd/dagu-tui@latest
```

For a source checkout:

```sh
go run ./cmd/dagu-tui
```

## Authentication

The client detects Dagu's `none`, `basic`, or `builtin` authentication mode from the server. Credentials use this precedence:

1. CLI flags
2. `DAGU_TUI_*` environment variables
3. JSON configuration file
4. Built-in defaults

For Dagu `builtin` mode, an API key is recommended:

```sh
export DAGU_TUI_API_KEY='dagu_...'
dagu-tui
```

A username and password can also be used. The TUI exchanges them for a JWT and keeps that token in memory:

```sh
export DAGU_TUI_USERNAME='operator'
export DAGU_TUI_PASSWORD='secret'
dagu-tui
```

The same username and password variables provide HTTP Basic authentication when Dagu uses `basic` mode. Prefer environment variables to password flags so the password does not appear in process arguments.

## Configuration

The default file is `~/.config/dagu-tui/config.json`:

```json
{
  "url": "http://127.0.0.1:8080",
  "auth_mode": "auto",
  "refresh": "2s",
  "history_limit": 25
}
```

Available environment variables are `DAGU_TUI_URL`, `DAGU_TUI_AUTH_MODE`, `DAGU_TUI_USERNAME`, `DAGU_TUI_PASSWORD`, `DAGU_TUI_API_KEY`, `DAGU_TUI_REFRESH`, and `DAGU_TUI_HISTORY_LIMIT`.

Run `dagu-tui -h` to see the equivalent flags. Use `--config` to select another JSON file.

## Keys

| Key | Action |
| --- | --- |
| `j`, `k`, arrows | Move or scroll |
| `enter` | Open workflow details |
| `r` | Start workflow |
| `x` | Stop active run |
| `R` | Retry failed run |
| `l` | Open logs |
| `/` | Filter workflows |
| `g` | Refresh |
| `tab`, `[`, `]` | Change log target |
| `esc` | Go back |
| `?` | Help |
| `q` | Quit from the workflow list |

## Development

```sh
go test ./...
go vet ./...
```

Run the opt-in smoke test against an installed `dagu` binary:

```sh
go test -tags=integration ./internal/dagu
```
