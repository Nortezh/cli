# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
make test                              # go test ./...  (all tests; ~51 across 6 packages)
make build                             # builds ./ntzh
make install                           # go install ./cmd/ntzh
make lint                              # golangci-lint run

go test ./internal/api/...             # single package
go test -run TestInvoke ./internal/api # single test
go build ./...                         # compile check
```

No integration tests yet — everything is `httptest.Server`-based. There is no live-backend smoke test wired up.

## Architecture

`ntzh` is a thin CLI over the `nortezh-backend` arpc HTTP API. The backend is not modified by this repo; the CLI just speaks its envelope protocol.

Module path: `github.com/nortezh/cli` (installable via `go install github.com/nortezh/cli/cmd/ntzh@latest`).

### Request flow
`cmd/ntzh/main.go` → cobra command in `internal/cli/` → typed wrapper in `internal/api/{project,deployment}.go` → `api.Client.Invoke(ctx, method, body, out)` → POST `BaseURL/<method>` with `{}` body if nil → unwrap `{ok, result, error}` envelope.

`api.Client.Invoke` is the single shim every backend call goes through. Typed wrappers are intentionally 3-line passthroughs — do not add logic there. Add new endpoints by writing one wrapper + one cobra subcommand.

Envelope handling: non-2xx → `*Error{Code:"http_error"}`; `ok:false` with `code:"UNAUTHORIZED"` → sentinel `ErrUnauthenticated` (mapped to "not logged in. Run 'ntzh login'" by `FormatCLIError` in `cmd/ntzh/main.go`).

### Auth (`internal/auth/`)
Two credential shapes, both implement `Creds.Apply(*http.Request)`:
- **Bearer** — written by `ntzh login` via Google relay + loopback HTTP server. Backend route is `GET /user/auth/?state=&callback=http://127.0.0.1:<port>/cb`. 7-day hard expiry, **no refresh** — on 401 the user re-runs `ntzh login`.
- **ServiceAccount** — `Authorization: Basic <email:key>` for CI.

Credentials live at `~/.config/ntzh/credentials.json` (mode 0600). `store.go` enforces the mode.

### Config (`internal/config/`)
`~/.config/ntzh/config.json` (0644) holds `{server}`. Resolution precedence for both server and project: **flag > env > file > default**.

Env vars: `NTZH_SERVER`, `NTZH_PROJECT`, `NTZH_LOCATION`, `NTZH_CONFIG_DIR` (the last overrides the whole config dir; used by tests).

**No stored project state.** Every project-scoped command requires `--project` (or `NTZH_PROJECT`); the CLI calls `project.list` on each invocation and resolves the user-supplied identifier to a **slug** by matching against Name, Slug (`no`), then ID — see `resolveProjectSlug` in `internal/cli/context.go`. All deployment API calls send the **slug** in the `project` field (not the internal ID). Do not introduce `default_project` or `project use`.

### Backend payload shapes
- All request/response JSON uses **camelCase** (`createdAt`, `actionStatus`, `lastDeployedAt`, `minReplicas`, `perPage`). Snake_case caused silent unmarshal failures (zero-value rows) before — keep struct tags camelCase.
- Pagination on `deployment.list`: `{"paginate":{"page":1,"perPage":40},"project":"<slug>"}`.
- Deployment-scoped methods (`deployment.get`, `deployment.deploy`, `deployment.rollback`, `deployment.logRevision`) all take `{project, location, name, ...}`. `--location` is auto-resolved from `deployment.list` if omitted (see `resolveLocation`); `NTZH_LOCATION` short-circuits the lookup.
- `deployment.deploy` accepts partial-update fields beyond `image`: `addEnv` (merge), `removeEnv` (delete keys), and pointer-shaped `port`, `protocol`, `internal`, `minReplica`, `maxReplica`. The CLI surfaces these via `api.DeployOptions` and `--set-env / --remove-env / --port / --protocol / --internal / --min-replica / --max-replica`. Only send pointer fields when the user passed the flag (use `cmd.Flags().Changed(...)` — never send zero values, they would overwrite real state).
- `envGroups` (project-scoped env group names) uses **replace** semantics, not merge: `nil` (field absent/`null`) leaves the linked groups unchanged, a non-nil slice replaces them, and an empty non-nil slice (`[]`) clears all links. Surfaced via `--env-group` (repeatable, replace) on both `deploy` and `create`, plus `--clear-env-groups` (bool, sends `[]`) on `deploy`; `cleanStrings` in `deployment.go` trims/drops blanks. On `deploy` `--env-group` is only sent when `Changed`, so omitting both flags preserves; the two flags are mutually exclusive. The backend merges the linked groups' vars into the revision spec env (inline `env` overrides); it does **not** write them into the deployment's `env` column.
- `ntzh envgroup` manages the groups with `envgroup.{list,get,create,update,delete}`. Every request has `project` and `name`. `create` and `update` also send `data` as `map[string]string`. `envgroup.update` **replaces** the whole `data` map. So `ntzh envgroup update` reads the group with `envgroup.get`, applies `--set-env` and `--remove-env`, and sends the full map. The backend stores the values as plain text. `envgroup.delete` fails with `ENVGROUP_LINKED` while a deployment links the group. The backend does not redeploy on `envgroup.update`, so `ntzh envgroup update` redeploys each `linkedDeployments` entry itself (`redeploy` in `deployment.go`: `deployment.get`, then `deployment.deploy` with the same image and the current `mountDataSecretPaths`); `--no-redeploy` skips it.
- `secretEnvs` binds env keys to project secrets by id (`{envName, secretId}`). Same replace semantics as `envGroups`: nil keeps the current bindings, a non-nil slice replaces them, `[]` clears them. The CLI takes `--secret-env KEY=SECRET` (secret **name**) on `create` and `deploy`, resolves the name with `secret.list` (values are never fetched), and sends the id. The secret must already exist: `ntzh secret create <name> --value` calls `secret.create` and prints only the returned name and id. `ntzh secret update <name> --value` finds the id and `valueRevision` with `secret.list`, calls `secret.update` with `expectedRevision`, then redeploys every deployment whose `secretEnvs` binds the id (found with `deployment.list` + `deployment.get`), after `waitSecretTarget` sees the new revision synced to its location. `--no-redeploy` skips it. `secret.create` does not sync the secret to any location, and the backend rejects a deploy with `DEPLOYMENT_SECRET_NOT_READY` until the secret is `synced` at the deployment's location. So before `create`/`deploy` with `--secret-env`, `prepareSecretEnvs` calls `secret.target.add {project, secretId, location}` per secret and polls `secret.target.list` until `api.SecretTarget.Ready()` (timeout `secretSyncTimeout`, 2m). Status `failed` is retried by the backend deployer, so the CLI keeps waiting. On `deploy`, `--clear-secret-envs` sends `[]`; omit both flags to preserve. The two flags are mutually exclusive, and a key cannot also be a plain env value. `deployment.get` returns `secretEnvs` as `{envName, secretId, secretName, state}`; the printer emits `SECRET_ENV:KEY  name (state)` and never the secret value.
- Pull secrets use the lowercase routes `pullsecret.{create,list,get,delete}` (not `pullSecret.*`). `create` takes `{project, location, name, serverUrl, username, password}`; `delete` takes `{project, location, name}`; `list` items are `{id, name, status, location, createdAt, createdByEmail}` with `status` 1 pending / 2 success. **`pullsecret.get` returns the password in plain text**: `api.PullSecretDetail` has no field for it, so it is dropped on decode, and `Client` redacts every JSON `password` key in `--debug` bodies. Never add a `Password` field to the response types. The CLI reads the password from `--password-stdin`, `--password`, or `NTZH_REGISTRY_PASSWORD`. `deployment.create`/`deploy` take `pullSecret` (name, pointer: nil keeps, `""` clears); the backend checks that it exists in the deployment's location. `deployment.get` returns it as `pullSecret`.
- Managed databases use `db.{postgres,redis}.{create,list,get,delete}` (one generic wrapper set in `api/database.go`, keyed by engine; CLI `ntzh database <engine> ...`, alias `db`). `get`/`delete` take `{project, name}` (no location). `create` takes `{project, location, name, password, storageSize (MB), cpu (cores), memory (MiB)}`; postgres adds `user` (required), `database`, `version` (16/18). No update route. `get` returns the password in plain text; the CLI clears `DatabaseDetail.Password` (`omitempty`) unless `--show-password` is passed. `delete` asks `[y/N]` on stdin unless `--yes`/`-y`. Status: postgres has `readiness` (pending/ready/failed/deleting); redis only `actionStatus` (1 pending, 2 success). `db.cnpg.*` and `db.mongo.*` exist on the backend but are not wired yet.
- Disks use `disk.{create,list,get,update,delete}` (`api/disk.go`, CLI `ntzh disk`). `create`/`update` take `{project, location, name, size}` (size in MB; `update` only grows, and the CLI reads the location with `disk.get`); `get`/`delete` take `{project, name}`. `actionStatus` is 1 pending, 2 success. `create`/`update` return `ACCESS_DENIED` when the billing account lacks the `disk` feature; `diskFeatureError` rewrites that message. `deployment.create`/`deploy` take `disk` (`{name, mountPath, subPath}`, pointer): nil keeps the current disk, `{name:""}` unmounts it. The CLI sends it from `--disk name:/abs/path[:subpath]` only when `Changed`, and `--disk ""` unmounts. `deployment.get` returns it as `disk`; the printer emits a `DISK` row when the name is set. `disk.get` `bindingDeployments` and the `DISK_IN_USE` check cover only `extraDiskMountData`, not `disk`.
- `deployment.create` and `deployment.deploy` take `command` and `args` (`[]string`, override the container entrypoint/args). Replace semantics on `deploy`: nil keeps, a non-nil slice replaces, `[]` clears. Surfaced via repeatable `--command` / `--args` (sent only when `Changed`) plus `--clear-command` / `--clear-args` on `deploy`. `deployment.get` returns them; the printer emits `COMMAND` / `ARGS` rows (space-joined) when set.
- `deployment.create` and `deployment.deploy` take a `logs` object, `{enabled, retention}`, where retention is 7d, 30d or 90d. It uses **replace** semantics. A nil value keeps the current setting, and an object replaces the whole setting. The backend fixes the rate. The CLI sends it from `--logs` and `--log-retention`, only when one of them is `Changed`, and `--log-retention` alone turns history on. `deployment.get` returns `logs` as null when history is off, and the printer shows it as a `LOGS` row.
- Mounted files: `deployment.create`/`deploy` take `mountDataChanges` (`[{type:"set"|"remove", key:path, value:content}]`), the legacy `mountData` (`map[path]content`, not used by the CLI), and `mountDataSecretPaths` (`map[path]{}`). Paths must be absolute; each value < 10 KiB, all < 500 KiB. The backend checks these limits only on `mountData`, so `parseMountFiles` checks them. The CLI sends `--mount-file /abs/path=./local-file` as `set` and `--remove-mount /abs/path` (deploy only) as `remove`. **Every `deploy` must send the current `mountDataSecretPaths`**: the backend deletes the stored content of each secret path that is not in the request. So `deploy` always calls `deployment.get` first and sends them back unchanged. The CLI does not set secret paths. `deployment.get` returns `mountData` (secret values as `"***"`) and `mountDataSecretPaths`; the printer emits `MOUNT:/path  <n> bytes: <first line>` (or `(secret)`), and TOON keeps the path case (`mount./path`).
- `deployment.get` returns `env` as `map[string]string` (deployment **inline** env only — group-provided vars live in the linked groups, not here) plus `envGroups` as `[]string` (ordered linked group names). `DeploymentDetail.Env` / `.EnvGroups` carry them; the printer emits an `ENV_GROUPS` row (comma-joined) then one `ENV:KEY  VALUE` row per key (sorted) after the main fields.

### Output (`internal/output/`)
`Printer` interface with three implementations selected by `--output`: `toon` (**default**, compact/agent-friendly — `toon.go`), `table` (`printer.go`), and `json`. Per-resource headers/rows live in `tables.go`; the TOON and table printers share them via `tableRows`/the `*DetailRows` funcs. TOON lists append a `count:` line and render empty as `<resource>: 0 found`; `output.Hints(w, format, ...)` appends AXI `help[]` next-step lines (no-op for `json`). Errors print to **stdout** via `FormatCLIError` (structured `error:` / `help:` lines), not stderr.

### CLI wiring (`internal/cli/`)
Global flags `--server`, `--project`, `--output`, `--debug` are defined on the root command. `context.go` builds an `api.Client` (+ `Creds` from the store) per invocation using the resolved config. `--debug` logs request/response to stderr with the `Authorization` header, every JSON `password` field, and the `value` field on `secret.*` methods redacted (not globally: `value` is also a DNS record field).

Deployment subcommands: `list`, `get`, `create`, `deploy`, `rollback`, `revisions`, `logs`. `revisions` calls `deployment.logRevision` and returns **revision history**. `logs` calls `deployment.logs`, which returns stored log lines, newest first. The request is `{project, location, name, start?, end?, query?, limit?, cursor?, levels?}`. The response is `{items:[{timestamp,replica,level,message}], start, end, hasMore, nextCursor}`. The CLI omits zero-value filters so the backend applies its defaults, the last hour and 200 lines. When `hasMore` is true, TOON and table output print a `--cursor` hint. `--output json` prints the whole result.

### Self-update (`internal/selfupdate/`)
`ntzh upgrade` (alias `update`, flag `--check`) is stdlib-only and talks to the public GitHub API — **not** the arpc backend, so it takes no `Client`/`Creds`. `LatestRelease` GETs `releases/latest`; `Newer` compares `major.minor.patch` (leading `v` and `-prerelease` stripped; unparseable current like `dev` counts as older); `Apply` downloads the archive named per `.goreleaser.yaml` (`archiveName` mirrors the `name_template`: title-cased OS, `x86_64` for amd64, `.zip` on Windows), extracts the `ntzh` binary, and atomically `os.Rename`s it over the running executable (Windows moves the old aside first). The command is wired with the injected `version` in `root.go`.

## Conventions specific to this repo

- Go 1.26. Cobra is the only direct dependency.
- `internal/` packages **are** used here (this is a CLI, not a backend service — the user's global "no internal/" rule applies to the haabiz backend, not this repo). Keep the existing layout.
- Backend method naming is `{module}.{action}` (e.g. `deployment.deploy`, `project.list`). Do not prepend `/api/v1`.
- All cobra commands return errors up to `main.go`, which calls `FormatCLIError` for user-friendly messages and exits non-zero. Don't `os.Exit` from subcommands.
- Backend payload shapes are assumed from the design spec; field-name drift is a known risk — verify against the real backend before changing types.
- Commit style: **Conventional Commits** (`<type>(<scope>): <summary>`, imperative, lowercase, no period, ≤72 chars). Types: feat, fix, refactor, docs, test, chore, perf, build, ci, style, revert.
- Do not put personal/machine-specific paths or identifiers into tracked files — this repo is public.

## Reference docs

- `README.md` — user-facing command reference
