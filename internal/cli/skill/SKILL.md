---
name: ntzh
description: Use when the user wants to deploy, ship, or release a service to Nortezh, or mentions `ntzh`, `nortezh`, or a Nortezh project/deployment.
---

# ntzh — Nortezh deploy

Thin CLI over the Nortezh arpc API. **This file is the complete command reference** — every subcommand and flag is listed below. Use it instead of running `ntzh help` / `ntzh <cmd> --help`, and never invent flags that aren't here. If something you need genuinely isn't documented, ask the user rather than guessing a command.

## Global flags & environment

Available on every command:

- `--project <name|slug>` — project, required for all project-scoped commands (or `NTZH_PROJECT`).
- `--server <url>` — API server (or `NTZH_SERVER`; else config file).
- `--output toon|table|json` — `toon` (default, compact/agent-friendly), `table` (aligned columns), or `json` (raw structured). Lists end with a `count:` line; empty lists print `<resource>: 0 found`.
- `--debug` — log HTTP request/response to stderr. It hides the Authorization header, every `password` field, and secret values.

Output & errors go to **stdout**. On failure the process exits non-zero and prints a structured `error:` line (plus a `help:` line with the fix when known) to stdout — read it instead of stderr.

Env vars: `NTZH_SERVER`, `NTZH_PROJECT`, `NTZH_LOCATION` (skips location lookup), `NTZH_CONFIG_DIR`, `NTZH_REGISTRY_PASSWORD` (password for `pull-secret create`). Precedence: **flag > env > config file > default**.

## Discover before you act — don't invent identifiers

If the user didn't supply a value, resolve it; never fabricate one:

- **Project** → `ntzh project list` (matches name, slug, or ID). `--project` / `NTZH_PROJECT` from the user wins.
- **Deployment name** → `ntzh deployment list --project=<p>`. This is the **first positional arg** of get/deploy/rollback/revisions — **not** the project.
- **Image** → from the user, the latest pushed tag, or ask. Never invent a tag.
- **Location** → omit `--location`; the CLI resolves it from `deployment list`. Only pass it if the user did, or when a command **requires** it (see below).

Confirm prod targets first: `ntzh deployment get <name> --project=<p>`.

## When a lookup fails, help — don't just relay the error

The CLI errors hard on bad identifiers (`project not found: <x>`, `could not resolve location for deployment <x>`). Don't stop there — recover:

1. **Re-list and match.** Re-run the relevant `list` and compare the user's value against the real names/slugs/IDs. A typo, casing, or partial name usually has one obvious match — use it.
2. **Guess the closest, then confirm.** If exactly one candidate is a near match, proceed with it and say which one you picked. If several are plausible, show the shortlist and ask. If none match, surface the full list rather than the raw error.
3. **Walk the chain.** A "location" failure usually means the deployment name itself is wrong — re-check it against `deployment list` before retrying. Resolve the project first, then the deployment, then the route/domain.

Never invent an image tag or a brand-new identifier — but a value the user *meant* and mistyped is fair to guess from the list.

## Auth

```sh
ntzh login                                                   # browser, 7-day bearer
ntzh login --service-account=<email> --key-file=<path>       # CI; --key-file=- reads stdin
ntzh login --service-account=<email> --key=<inline-key>      # inline key (not with --key-file)
ntzh whoami                                                  # print current account email
ntzh logout                                                  # delete stored credentials
```

On `not logged in`, re-run `ntzh login`. There is no refresh — a 401 means re-login.

## Projects

```sh
ntzh project list                       # the only project subcommand
```

## Deployments

A deployment has a `name` (e.g. `api`, `web`) and numbered revisions.

```sh
ntzh deployment list   --project=<p>
ntzh deployment get    <name> --project=<p>            # --location auto-resolved
ntzh deployment create <name> --project=<p> --location=<l> --image=<img:tag> [opts]
ntzh deployment deploy <name> --project=<p> --image=<img:tag> [opts]   # --location auto
ntzh deployment rollback  <name> --project=<p> --to=<revision>         # --location auto
ntzh deployment revisions <name> --project=<p>                         # revision history
ntzh deployment logs      <name> --project=<p> [--since 30m] [--level error] [-q words]
```

### Update env / image / scaling — use `deploy`

`deploy` creates a new revision and patches fields in the same revision. Omitted flags = unchanged (never send a zero value — it would overwrite real state).

```sh
ntzh deployment deploy api --project=<p> --image=img:v2 \
  --set-env DB_URL=postgres://... --set-env DEBUG=true \   # merge (repeatable)
  --remove-env STALE_FLAG \                                # delete a key (repeatable)
  --secret-env DB_PASSWORD=db-password \                   # replace secret bindings (repeatable)
  --port 8080 --protocol http --internal=false \
  --min-replica 1 --max-replica 3
```

`--image` is **required** on `deploy`. To change only env/scaling, still pass the current image (from `deployment get`). Returns when the revision is accepted — does **not** wait for rollout. Poll with `deployment get` or `deployment revisions`.

`deployment get <name>` shows current env (TOON keys prefixed `env.`, table rows prefixed `ENV:`, or the `env` object under `--output json`). Secret bindings show as `secret_env.KEY: name (state)`. The output does not include the secret value.

`--secret-env KEY=SECRET` binds an env key to a project secret by name. Create the secret first (`ntzh secret create <name> --project=<p> --value=$VALUE`); the flag never creates one. The CLI syncs the secret to the deployment's location and waits until it is ready (up to 2 minutes) before it deploys. On `deploy` it replaces every secret binding; `--clear-secret-envs` removes them all. Omit both to keep the current bindings. The same key cannot also be a plain `--env` or `--set-env` value. `create` takes `--secret-env` too. `ntzh secret update <name> --project=<p> --value=$VALUE` replaces the value and redeploys every deployment that binds it, after the sync (`--no-redeploy` skips it).

### Private registry images — `--pull-secret`

A private image (for example `ghcr.io/<org>/<private-repo>`) needs a pull secret in the **same location** as the deployment. Pass `--pull-secret <name>` on `create` or `deploy`. A `deploy` without the flag keeps the current pull secret. `--pull-secret ""` removes it. `deployment get` shows it in the `PULL_SECRET` row. See [Pull secrets](#pull-secrets) to find or create one.

`DEPLOYMENT_INVALID_PULL_SECRET` means that no pull secret with that name exists in the deployment's location.

### Container command / args — `--command`, `--args`

`create` and `deploy` take `--command` and `--args`: one element per flag, order kept (e.g. `--command /app/backoffice --args serve --args=--port=8080`). Use `=` for an element that starts with `-`. On `deploy` each flag replaces the whole list; `--clear-command` / `--clear-args` remove the override. Omit them to keep the current values. `deployment get` shows `COMMAND` / `ARGS` rows.

### CPU and memory — `--cpu-request`, `--cpu-limit`, `--memory-request`, `--memory-limit`

`create` and `deploy` take these flags with Kubernetes quantities (`1`, `500m`, `512Mi`, `1Gi`). The value must exactly match a cluster allocatable value, or the backend returns `DEPLOYMENT_INVALID_CPU` / `DEPLOYMENT_INVALID_MEMORY` / `DEPLOYMENT_INVALID_CPU_LIMIT`. On `deploy`, omitted flags keep the current values (the CLI reads the current object and writes a full replacement). An empty value clears that field. Memory request `0` or empty is `Shared`. The current backend stores `--memory-limit` but does not apply a memory limit to the workload. `deployment get` shows `CPU`, `CPU_LIMIT`, `MEMORY`, `MEMORY_LIMIT`.

### Persistent disk — `--disk`

`create` and `deploy` take `--disk <name>:/abs/path[:subpath]` to mount a disk from `ntzh disk`. A `deploy` without the flag keeps the current disk. `--disk ""` unmounts it. `deployment get` shows it in the `DISK` row.

```sh
ntzh disk list   --project=<p>                            # name, location, size, used, status
ntzh disk create <name> --project=<p> --location=<l> --size=<MB>
ntzh disk update <name> --project=<p> --size=<MB>          # grow only
ntzh disk delete <name> --project=<p> --yes                # unmount it from deployments first
```

`ACCESS_DENIED` on `disk create` / `update` means the project's billing account does not have the disk feature. Tell the user; do not retry.

### `create` vs `deploy` — flag names differ ⚠️

- **`create`** (new deployment): requires `--image` **and** `--location`. Env flag is **`--env KEY=VALUE`** (repeatable). Has `--type WebService|Worker|CronJob|InternalTCPService` (default WebService) and `--schedule "<cron>"` (required for `CronJob`).
- **`deploy`** (new revision of existing): requires `--image`; `--location` auto-resolves. Env flags are **`--set-env` / `--remove-env`** (NOT `--env`).

`create` has no `--set-env`; `deploy` has no `--env`/`--type`/`--schedule`. Both share `--port`, `--protocol`, `--internal`, `--min-replica`, `--max-replica`, `--pull-secret`, `--disk`, `--command`, `--args`, `--cpu-request`, `--cpu-limit`, `--memory-request`, `--memory-limit`.

```sh
ntzh deployment create api     --project=<p> --location=<l> --image=img:v1 --port=8080 --min-replica=1 --max-replica=3
ntzh deployment create worker  --project=<p> --location=<l> --image=img:v1 --type=Worker
ntzh deployment create nightly --project=<p> --location=<l> --image=img:v1 --type=CronJob --schedule="0 2 * * *"
```

`rollback --to <n>` must be a positive revision number from `deployment revisions`. `revisions` returns **revision history**, not log lines.

### Logs

`deployment logs <name>` searches stored log lines, newest first. The default window is the last hour. Set it with `--since`, or with `--start` and `--end` in RFC3339. The window can be at most 31 days wide and can't reach back more than 90 days.

`--query` keeps lines that contain every word. `--level` takes fatal, error, warn, info, debug, trace or none. If the output prints a `--cursor=...` hint, run the command again with the same filters plus that cursor to get older lines.

The backend stores lines only while log history is on. Turn it on with `deploy --logs`, and add `--log-retention 7d|30d|90d` to choose how long it keeps them. `--logs` alone resets retention to 7d. The error `DEPLOYMENT_LOGS_NOT_SUPPORTED` means the location lacks the logs-v2 feature.

## Pull secrets

A pull secret holds registry credentials for private images. It belongs to one project and one location.

```sh
ntzh pull-secret list --project=<p>                      # name, location, status
ntzh pull-secret get <name> --project=<p>                # server URL and username, never the password
printf '%s' "$REGISTRY_TOKEN" | ntzh pull-secret create <name> --project=<p> --location=<l> \
  --registry=ghcr.io --username=<user> --password-stdin
ntzh pull-secret delete <name> --project=<p>             # --location optional, the CLI finds it
```

`create` requires `--location` (or `NTZH_LOCATION`), `--registry`, `--username` and a password. It reads the password from the first of `--password-stdin`, `--password` and `NTZH_REGISTRY_PASSWORD`.

Rules for agents:

- Check `pull-secret list` first. Reuse a pull secret that exists in the deployment's location.
- Create one only when the user asks and the token is already in an env var. Pass it with `--password-stdin` or `NTZH_REGISTRY_PASSWORD="$VAR"`.
- Never put a token value in a command, never use `--password` with a literal value, and never echo, print or log a token.

## Env groups

An env group is a project-wide set of env vars. Link it with `--env-group <name>` on `deployment create` / `deploy`.

```sh
ntzh envgroup list   --project=<p>                        # name, variable count
ntzh envgroup get    <name> --project=<p>                 # values (plain text) and linked deployments
ntzh envgroup create <name> --project=<p> --set-env KEY=VALUE
ntzh envgroup update <name> --project=<p> --set-env KEY=VALUE --remove-env KEY   # other keys stay; redeploys linked deployments
ntzh envgroup delete <name> --project=<p>                 # fails while a deployment links it
```

`update` redeploys each linked deployment with its current image (`--no-redeploy` skips it). Do not put secrets in an env group; use `ntzh secret`.

## Domains

A domain is tied to one cluster (`--location`). Domain is a **positional** arg.

```sh
ntzh domain list   --project=<p>
ntzh domain get    <domain> --project=<p>                       # verification / DNS hints
ntzh domain create <domain> --project=<p> --location=<l> [--wildcard] [--cdn]
ntzh domain delete <domain> --project=<p>
```

`--location` is **required** on `domain create`. `--wildcard` for `*.acme.com`; `--cdn` enables the paid CDN.

## Routes

A route binds `(domain, path)` to a web-service deployment. The domain must already be registered (`domain create`). Domain and path are **flags here** (unlike domain commands).

```sh
ntzh route list   --project=<p> [--search=<substr>]
ntzh route get    --project=<p> --domain=<d> --path=/
ntzh route create --project=<p> --domain=<d> --path=/ --target=<deployment-name> [--rewrite-path=/$1] [--skip-domain-verify]
ntzh route delete --project=<p> --domain=<d> --path=/
```

`--domain`, `--path`, `--target` are **required** on `create`. `--target` takes a deployment **name** — the CLI prepends `deployment://` automatically. `--location` auto-resolves from the target deployment if omitted. `--path` must start with `/`.
