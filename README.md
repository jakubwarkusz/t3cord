<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.png">
  <img alt="t3cord: Discord Rich Presence for T3 Code. Active project, branch, model and daily tokens." src=".github/assets/banner-light.png">
</picture>

<br>

`t3cord` is a zero-dependency Discord Rich Presence daemon and CLI for [T3 Code](https://github.com/pingdotgg/t3code). It reads `~/.t3/userdata/statev2.sqlite` in read-only mode using Node's built-in `node:sqlite`, aggregates daily and session token usage from T3 Code's local usage cache, and publishes live presence over Discord's local IPC socket.

## Install

Requires Node 24.11+ or 26+. Run directly without installing:

```sh
npx t3cord start
```

Or install globally (recommended if you want background autostart):

```sh
pnpm add -g t3cord
# or
npm install -g t3cord
```

## Quick start

`t3cord` ships with a default Discord application ID and art assets, so you can run it immediately:

```sh
t3cord preview
t3cord start
```

To customize templates, privacy rules, or use your own Discord Application ID:

```sh
t3cord init
# or with a custom Discord app:
t3cord init --client-id <YOUR_CLIENT_ID>
```

To run `t3cord` in the background on login (`launchd` on macOS, `systemd --user` on Linux, Task Scheduler on Windows):

```sh
t3cord service install
```

## Commands

| Command                    | What it does                                                                                                   |
| -------------------------- | -------------------------------------------------------------------------------------------------------------- |
| `t3cord init [--yes]`      | Interactive setup wizard for `~/.config/t3cord/config.json` (pass `--yes` or `--client-id` to skip prompts).   |
| `t3cord preview`           | Prints the current T3 Code snapshot, token usage, and computed Discord activity without connecting to Discord. |
| `t3cord doctor`            | Checks Node, T3 Code database, usage cache, Discord IPC socket, and autostart service health.                  |
| `t3cord start`             | Watches T3 Code's SQLite WAL and syncs presence over local Discord IPC.                                        |
| `t3cord service install`   | Installs and starts a background autostart service (`launchd`, `systemd`, or Windows Task Scheduler).          |
| `t3cord service uninstall` | Stops and removes the background autostart service.                                                            |
| `t3cord service status`    | Shows whether the background autostart service is running along with recent logs.                              |

All commands accept `--config <path>` to override `~/.config/t3cord/config.json`.

## Configuration

Config lives at `~/.config/t3cord/config.json`. Every field is optional and falls back to defaults.

### Template variables

Templates are configured under `templates` (`detailsRunning`, `detailsWaiting`, `detailsIdle`, `stateRunning`, `stateWaiting`, `stateIdle`) and automatically clamped to Discord's 2 to 128 character limits.

| Variable                             | Example                                                                           |
| ------------------------------------ | --------------------------------------------------------------------------------- |
| `{project}`                          | `t3cord` (or `Private Project` when hidden)                                       |
| `{branch}` / `{branch_suffix}`       | `main` / ` (main)`                                                                |
| `{thread}`                           | Thread title (empty when `privacy.hideThreadTitle` is `true`)                     |
| `{provider}`                         | `Claude`, `Codex`, `Antigravity`, `Cursor`, `Grok`, `OpenCode`, `Muse Code`, `Pi` |
| `{model}`                            | `claude-opus-5-5`                                                                 |
| `{status}`                           | `running`, `waiting`, `idle`                                                      |
| `{agent_summary}`                    | `Agent running`, `2 agents running`, `Idle`                                       |
| `{running_agents}`                   | `2`                                                                               |
| `{waiting_requests}`                 | `1`                                                                               |
| `{active_subagents}`                 | `1`                                                                               |
| `{tokens_today}` / `{tokens_suffix}` | `1.5M` / ` • 1.5M tok`                                                            |
| `{tokens_session}`                   | `150K`                                                                            |
| `{cost_today}` / `{cost_suffix}`     | `$4.25` / ` • $4.25`                                                              |
| `{cost_session}`                     | `$0.85`                                                                           |

### Privacy

Thread titles are hidden by default (`hideThreadTitle: true`). Projects can be masked by exact name, glob (`secret-*`), or regex (`/^client-/`):

```json
{
	"privacy": {
		"hideAllProjects": false,
		"hideThreadTitle": true,
		"privateProjectLabel": "Private Project",
		"scratchProjectLabel": "Scratch",
		"hiddenProjects": ["client-*", "/^internal-/"],
		"allowedProjects": []
	}
}
```

When a project matches `hiddenProjects` (or does not match a non-empty `allowedProjects`), its name is replaced with `privateProjectLabel` and its branch and thread title are suppressed.

### Buttons

You can show up to two buttons on your Discord card via `templates.showRepositoryButton` (resolves `git remote origin` for visible GitHub repositories) and `templates.buttons`:

```json
{
	"templates": {
		"showRepositoryButton": true,
		"buttons": [{ "label": "Website", "url": "https://wrksz.dev" }]
	}
}
```

## Discord art assets

Upload 512x512 PNG icons in **Discord Developer Portal -> Rich Presence -> Art Assets** using these keys:

| Asset key              | Used for                   |
| ---------------------- | -------------------------- |
| `t3code`               | Large image (T3 Code logo) |
| `provider-codex`       | Codex badge                |
| `provider-claude`      | Claude badge               |
| `provider-cursor`      | Cursor badge               |
| `provider-grok`        | Grok badge                 |
| `provider-opencode`    | OpenCode badge             |
| `provider-antigravity` | Antigravity badge          |
| `provider-muse`        | Muse Code badge            |
| `provider-pi`          | Pi badge                   |
| `provider-agent`       | Fallback provider badge    |

## Development

```sh
pnpm verify
```

Runs `oxfmt --check`, `oxlint --deny-warnings`, `tsc --noEmit`, `vitest run`, and `tsdown`.

## License

[MIT](LICENSE)
