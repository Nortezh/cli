# ntzh

> Command-line client for the [Nortezh](https://nortezh.com) deployment platform.

[![Go Reference](https://pkg.go.dev/badge/github.com/nortezh/cli.svg)](https://pkg.go.dev/github.com/nortezh/cli)
[![Go Report Card](https://goreportcard.com/badge/github.com/nortezh/cli)](https://goreportcard.com/report/github.com/nortezh/cli)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

`ntzh` lets you list projects, ship new container images, roll back to a previous
revision, inspect deployment history, and manage routes/domains — straight from
your terminal or CI pipeline.

## Table of Contents

- [Installation](#installation)
- [Quick start](#quick-start)
- [Authentication](#authentication)
- [Usage](#usage)
- [Configuration](#configuration)
- [Scripting & CI](#scripting--ci)
- [Shell completion](#shell-completion)
- [Development](#development)
- [License](#license)

## Installation

### Homebrew (macOS / Linux)

```sh
brew install Nortezh/tap/ntzh
```

### Install script (macOS / Linux)

Downloads the right prebuilt binary for your OS/arch into `/usr/local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/Nortezh/cli/main/install.sh | sh
```

Override the version or target directory with `VERSION=v0.5.0` and
`BINDIR=$HOME/.local/bin`.

### Prebuilt binaries

Download an archive for your platform from the
[releases page](https://github.com/Nortezh/cli/releases), extract it, and put
`ntzh` somewhere on your `PATH`.

### From source

```sh
go install github.com/nortezh/cli/cmd/ntzh@latest
```

This installs the `ntzh` binary to `$(go env GOPATH)/bin`. Make sure that
directory is on your `PATH`.

### AI coding agent skill (optional)

`ntzh` bundles a `SKILL.md` that teaches AI coding agents how to drive
this CLI (deploy recipe, flag shapes, where to look for more help).
One command installs it for every supported agent:

```sh
ntzh skill install                    # install for Claude Code and Codex
ntzh skill install --target=claude    # only Claude Code (also read by opencode)
ntzh skill install --target=codex     # only OpenAI Codex
ntzh skill install --force            # overwrite existing copies
```

Install locations:

| Target  | Path                                | Agents that read it      |
| ------- | ----------------------------------- | ------------------------ |
| claude  | `~/.claude/skills/ntzh/SKILL.md`    | Claude Code, opencode    |
| codex   | `~/.agents/skills/ntzh/SKILL.md`    | OpenAI Codex CLI         |

### From a clone

```sh
git clone https://github.com/nortezh/cli.git
cd cli
make install        # go install ./cmd/ntzh
# or
make build          # produces ./ntzh
```

Requires Go 1.26 or newer.

### Updating

`ntzh` can update itself in place:

```sh
ntzh upgrade            # check GitHub and install the latest release
ntzh upgrade --check    # only report whether a newer version exists
ntzh update             # alias for 'ntzh upgrade'
```

Replacing the binary requires write access to its directory. If `ntzh` lives in
a system path (e.g. `/usr/local/bin`), re-run with `sudo` or use the install
script above. Homebrew installs should be updated with `brew upgrade` instead.

## Quick start

```sh
ntzh login                                        # open the browser, sign in
ntzh project list
ntzh deployment list --project=acme
ntzh deployment deploy staging-bo \
  --project=acme \
  --image=ghcr.io/acme/api:v1.2.3 \
  --location=bkk-1
```

## Authentication

`ntzh` supports two credential types. Both are stored at
`~/.config/ntzh/credentials.json` with mode `0600`.

| Mode               | Command                                                                    | When to use                |
| ------------------ | -------------------------------------------------------------------------- | -------------------------- |
| **Browser**        | `ntzh login`                                                               | Interactive use on a laptop |
| **Service account**| `ntzh login --service-account=ci@acme.com --key-file=./key.txt`            | CI / headless environments  |

```sh
ntzh whoami         # show current identity
ntzh logout         # remove stored credentials
```

> **Heads up:** Browser tokens expire after **7 days** and are **not refreshed
> automatically**. Re-run `ntzh login` when prompted. Service-account
> credentials do not expire.

## Usage

### Projects

```sh
ntzh project list
ntzh project list --output=json
```

### Deployments

`--project` accepts a project name, slug (the `no` field), or internal ID.
`--location` (cluster ID) is auto-detected via `deployment.list` when omitted.

```sh
# List
ntzh deployment list --project=<project>

# Inspect one
ntzh deployment get <deployment> --project=<project> --location=<location>

# Ship a new image (optionally patch env, ports, replicas in the same revision)
ntzh deployment deploy <deployment> \
  --project=<project> \
  --image=<image> \
  --location=<location> \
  [--set-env KEY=VALUE ...] [--remove-env KEY ...] \
  [--secret-env KEY=SECRET ...] [--clear-secret-envs] \
  [--pull-secret <name>] \
  [--command <elem> ...] [--clear-command] [--args <elem> ...] [--clear-args] \
  [--mount-file /abs/path=./local-file ...] [--remove-mount /abs/path ...] \
  [--disk <name>:/abs/path[:subpath] | --disk ""] \
  [--cpu-request <qty>] [--cpu-limit <qty>] \
  [--memory-request <qty>] [--memory-limit <qty>] \
  [--port <n>] [--protocol <p>] [--internal=<bool>] \
  [--min-replica <n>] [--max-replica <n>] \
  [--logs=<bool>] [--log-retention 7d|30d|90d]

# Roll back to a previous revision
ntzh deployment rollback <deployment> \
  --project=<project> \
  --to=<revision> \
  --location=<location>

# Revision history (newest first)
ntzh deployment revisions <deployment> --project=<project> --location=<location>

# Stored log history (newest first; default window: last hour)
ntzh deployment logs <deployment> --project=<project> \
  [--since 30m | --start <RFC3339> [--end <RFC3339>]] \
  [--query "<words>"] [--level error,warn] [--limit <n>] [--cursor <c>]
```

#### Example

```sh
ntzh deployment deploy staging-bo \
  --project=acme \
  --image=ghcr.io/acme/api:v1.2.3 \
  --location=bkk-1
```

Deployment list fields: `name`, `type`, `status`, `location`, `replicas`,
`last_deployed` (lowercased in TOON; uppercased columns in table mode).

`ntzh deployment get <name>` prints the current env (`env.KEY` keys in TOON,
`ENV:KEY` rows in table mode, or the `env` object under `--output=json`). Use `--set-env` / `--remove-env`
on `deploy` to patch it — each flag is optional, omitted flags leave the value
unchanged.

`--secret-env KEY=SECRET` binds an env key to a project secret by name. The
secret must already exist (`ntzh secret create`); the flag does not create
one. Before the deploy, the CLI syncs each bound secret to the deployment's
location and waits until it is ready (up to 2 minutes; it prints
`preparing secret <name> at <location>...` to stderr while it waits).
On `deploy` it replaces every secret binding; `--clear-secret-envs`
removes them all. Omit both to keep the current bindings. The same key cannot
also be a plain env value. `deployment get` shows the secret name and state
(`secret_env.KEY`), never the secret value.

`--pull-secret <name>` on `create` and `deploy` tells Nortezh which pull
secret to use for a private image. The pull secret must be in the same
location as the deployment (see [Pull secrets](#pull-secrets)). On `deploy`,
`--pull-secret ""` removes it. A `deploy` without the flag keeps the current
pull secret. `deployment get` shows it in the `PULL_SECRET` row.

`--command` and `--args` on `create` and `deploy` override the container
command and args. Give one element per flag; the order is kept. Use the `=`
form for an element that starts with `-`:

```sh
ntzh deployment deploy backoffice --project=acme --image=img:v2 \
  --command /app/backoffice --args serve --args=--port=8080
```

On `deploy`, each flag replaces the whole list. `--clear-command` and
`--clear-args` remove the override, so the image default applies. A `deploy`
without these flags keeps the current values. `deployment get` shows them in
the `COMMAND` and `ARGS` rows.

`--mount-file /abs/path=./local-file` on `create` and `deploy` mounts the
content of a local file at an absolute path in the container (repeatable).
On `deploy`, `--remove-mount /abs/path` removes a mounted file (repeatable).
Other mounted files are kept. Each file must be less than 10 KiB, and the
files you pass must be less than 500 KiB in total.

```sh
ntzh deployment deploy api --project=acme --image=img:v2 \
  --mount-file /etc/app/config.yaml=./config.yaml --remove-mount /etc/app/old.yaml
```

Every `deploy` reads the deployment first and sends back its secret mount
paths, so secret files set in the web console are kept. The CLI cannot set
secret mount files. `deployment get` shows one `MOUNT:/path` row per file
(`mount./path` in TOON) with its size and first line, for example
`312 bytes: server: …`. A secret file shows `(secret)`. Use `--output=json`
to see the full content.

`--disk <name>:/abs/path[:subpath]` on `create` and `deploy` mounts a disk
(see [Disks](#disks)) at an absolute path in the container. The optional
subpath is a relative path in the disk. On `deploy`, `--disk ""` unmounts the
disk. A `deploy` without the flag keeps the current disk. `deployment get` shows it in the `DISK` row.

```sh
ntzh deployment deploy api --project=acme --image=img:v2 --disk data:/var/lib/app
```

`--cpu-request`, `--cpu-limit`, `--memory-request` and `--memory-limit` set
CPU and memory on `create` and `deploy`. Values are Kubernetes quantities
(`1`, `500m`, `512Mi`, `1Gi`) and must exactly match one of the target
cluster's allocatable values, or the backend returns
`DEPLOYMENT_INVALID_CPU`, `DEPLOYMENT_INVALID_MEMORY` or
`DEPLOYMENT_INVALID_CPU_LIMIT`. On `deploy`, omitted resource flags keep
the current values: the CLI reads the current resource object and writes a
full replacement. An empty value clears that field. Memory request `0` or
empty shows as `Shared`. The current backend stores `--memory-limit` but
does not apply a memory limit to the workload. `deployment get` shows
`CPU`, `CPU_LIMIT`, `MEMORY` and `MEMORY_LIMIT`.

```sh
ntzh deployment deploy api --project=acme --image=img:v2 \
  --memory-request=512Mi --cpu-request=1
ntzh deployment deploy api --project=acme --image=img:v2 --memory-request=""
```

`ntzh deployment logs` reads only lines written while log history was on.
Turn it on with `deploy --logs` (or `create --logs`), optionally with
`--log-retention 30d`; `--logs=false` turns it off. The setting is replaced as
a whole, so `--logs` alone resets retention to `7d`. `deployment get` shows it
as `LOGS on (7d)` / `off`. When more lines remain, the output prints the
`--cursor` for the next older page. Pass it with the same filters.

### Secrets

```sh
ntzh secret create <name> --project=<project> --value=<value>
ntzh secret update <name> --project=<project> --value=<value> [--no-redeploy]
```

Create the secret before `--secret-env`. The value is not printed back.
Prefer `--value=$TOKEN` so it stays out of shell history.

`update` replaces the value. Then it redeploys each deployment that binds the
secret, with its current image, after the new value is synced to the
deployment's location. Use `--no-redeploy` to skip this; the deployments then
get the new value at their next deploy.

### Env groups

An env group is a named set of env vars that many deployments can share.
Link it with `--env-group <name>` on `deployment create` or `deploy`.

```sh
ntzh envgroup list --project=<project>
ntzh envgroup get <name> --project=<project>
ntzh envgroup create <name> --project=<project> [--set-env KEY=VALUE ...]
ntzh envgroup update <name> --project=<project> [--set-env KEY=VALUE ...] [--remove-env KEY ...] [--no-redeploy]
ntzh envgroup delete <name> --project=<project>
```

`update` reads the group, applies the flags, and saves the full result.
Keys that you do not name keep their values. Then it redeploys each linked
deployment with its current image, so it gets the new values. Use
`--no-redeploy` to skip this; the deployments then get the new values at
their next deploy. `get` shows the values and the linked
deployments. The backend stores the values as plain text, so put secrets in
`ntzh secret`. `delete` fails while a deployment links the group.

### Databases

ntzh manages Postgres and Redis databases. Each database belongs to one
project and one location. You cannot change a database after create. To change
it, delete it and create it again.

```sh
ntzh database postgres list --project=<project>          # alias: ntzh db ...
ntzh database postgres get <name> --project=<project> [--show-password]
ntzh database postgres create <name> --project=<project> --location=<location> \
  --user=<user> [--database=<db>] [--version=16|18] \
  --cpu=<cores> --memory=<MiB> --storage=<MB> --password-stdin
ntzh database postgres delete <name> --project=<project> [--yes]

ntzh database redis list|get|delete ...                  # same as postgres
ntzh database redis create <name> --project=<project> --location=<location> \
  --cpu=<cores> --memory=<MiB> --storage=<MB> --password-stdin
```

`create` reads the password from `--password-stdin`, `--password` or
`NTZH_DB_PASSWORD`, in that order. Nortezh creates the database in the
background, so run `get` until `STATUS` is `ready`. `ENDPOINT` is empty until
then.

`get` hides the password. `--show-password` adds it to the output, for example
to pass it to another command:

```sh
PW=$(ntzh db postgres get main --project=acme --show-password --output=json | jq -r .password)
```

`delete` also deletes all data. It asks for confirmation on stdin. In scripts,
pass `--yes` or `-y` to skip the question.

### Disks

A disk is persistent storage. Each disk belongs to one project and one
location. Sizes are in MB.

```sh
ntzh disk list --project=<project>
ntzh disk get <name> --project=<project>
ntzh disk create <name> --project=<project> --location=<location> --size=<MB>
ntzh disk update <name> --project=<project> --size=<MB>
ntzh disk delete <name> --project=<project> [--yes]
```

The project's billing account must have the disk feature. If it does not,
`create` and `update` fail with `ACCESS_DENIED`. Nortezh applies `create`,
`update` and `delete` in the background, so run `get` until `STATUS` is
`success`. `update` only grows a disk; a smaller size fails with
`DISK_CANNOT_DECREASE_SIZE`.

`delete` also deletes all data and asks for confirmation (`--yes` skips it).
The backend does not check deployments that mount the disk with `--disk`, so
unmount it first.

### Pull secrets

A pull secret holds the registry credentials that Nortezh uses to pull a
private image. Each pull secret belongs to one project and one location.

```sh
ntzh pull-secret list --project=<project>
ntzh pull-secret get <name> --project=<project>
ntzh pull-secret create <name> --project=<project> --location=<location> \
  --registry=<server-url> --username=<user> --password-stdin
ntzh pull-secret delete <name> --project=<project> [--location=<location>]
```

`create` reads the password from the first of these:

1. `--password-stdin`: the password on stdin.
2. `--password`: the password as a flag value. This puts the password in your
   shell history and the process list, so use it only for tests.
3. `NTZH_REGISTRY_PASSWORD`: the password in an env var.

ntzh never prints the password. `create` prints the name, id, location and
registry. `get` prints the server URL and username, also with
`--output=json`. `--debug` replaces every `password` field with `[REDACTED]`.

`delete` without `--location` finds the location with `pull-secret list`.

#### Example: deploy a private GHCR image

Keep the token in an env var, for example a CI secret. Do not type it in the
command.

```sh
# Create the pull secret once per project and location.
printf '%s' "$GHCR_TOKEN" | ntzh pull-secret create ghcr \
  --project=acme --location=bkk-1 \
  --registry=ghcr.io --username=acme-bot --password-stdin

# Or read the password from the env var.
NTZH_REGISTRY_PASSWORD="$GHCR_TOKEN" ntzh pull-secret create ghcr \
  --project=acme --location=bkk-1 \
  --registry=ghcr.io --username=acme-bot

# Use it on a new deployment, or on the next revision of an existing one.
ntzh deployment create api --project=acme --location=bkk-1 \
  --image=ghcr.io/acme/api:v1.0.0 --pull-secret=ghcr
ntzh deployment deploy api --project=acme \
  --image=ghcr.io/acme/api:v1.2.3 --pull-secret=ghcr

# Later deploys keep the pull secret. Remove it with an empty value.
ntzh deployment deploy api --project=acme \
  --image=ghcr.io/acme/api:v1.2.4 --pull-secret=""

ntzh pull-secret delete ghcr --project=acme
```

### Domains

```sh
ntzh domain list   --project=<project>
ntzh domain get    <domain> --project=<project>
ntzh domain create <domain> --project=<project> --location=<location> [--wildcard] [--cdn]
ntzh domain delete <domain> --project=<project>
```

### Routes

A route binds `(domain, path)` to a web-service deployment. The owning project
must already have the domain registered.

```sh
ntzh route list   --project=<project> [--search=<q>]
ntzh route get    --project=<project> --domain=<domain> --path=<path>
ntzh route create --project=<project> --domain=<domain> --path=<path> --target=<deployment> \
  [--location=<location>] [--rewrite-path=<expr>] [--skip-domain-verify]
ntzh route delete --project=<project> --domain=<domain> --path=<path>
```

`--target` accepts a deployment name (e.g. `api-prod`); the CLI prepends
`deployment://` for you. `--location` is auto-resolved from the target
deployment when omitted.

## Configuration

`ntzh` reads two files from `~/.config/ntzh/`:

```
~/.config/ntzh/config.json       # { "server": "https://api.nortezh.com" }
~/.config/ntzh/credentials.json  # 0600 — bearer or service_account
```

### Environment variables

| Variable                 | Purpose                                                  |
| ------------------------ | -------------------------------------------------------- |
| `NTZH_SERVER`            | Override the API server URL                              |
| `NTZH_PROJECT`           | Default `--project` for project-scoped commands          |
| `NTZH_LOCATION`          | Default `--location`, skips the `deployment.list` lookup |
| `NTZH_CONFIG_DIR`        | Override `~/.config/ntzh`                                |
| `NTZH_REGISTRY_PASSWORD` | Registry password for `pull-secret create`               |

### Precedence

```
flag  >  env var  >  config file  >  default
```

## Scripting & CI

| Flag             | Purpose                                                                        |
| ---------------- | ------------------------------------------------------------------------------ |
| `--output=toon`  | Default: compact, agent-friendly output (lists end with a `count:` line)       |
| `--output=json`  | Emit raw structured responses (parse with `jq`)                                |
| `--output=table` | Aligned human-readable columns                                                 |
| `--debug`        | Log HTTP request/response to stderr, without the Authorization header, passwords or secret values |

```sh
# GitHub Actions example
- name: Deploy
  env:
    NTZH_PROJECT: acme
  run: |
    ntzh login \
      --service-account=ci@acme.com \
      --key-file=<(echo "$NTZH_KEY")
    ntzh deployment deploy api \
      --image=ghcr.io/acme/api:${{ github.sha }} \
      --location=bkk-1
```

All commands exit non-zero on failure; output and structured errors (an `error:`
line, plus a `help:` line with the fix when known) are written to stdout.

## Shell completion

`ntzh` ships completion scripts for `bash`, `zsh`, `fish`, and `powershell`
via `ntzh completion <shell>`.

### zsh

Quick test in the current shell:

```sh
source <(ntzh completion zsh)
compdef _ntzh ntzh
```

Persistent install — make sure `compinit` is enabled in your `~/.zshrc`:

```sh
autoload -Uz compinit && compinit
```

Then write the script to a directory on your `fpath`:

```sh
ntzh completion zsh > "${fpath[1]}/_ntzh"
# or, on Homebrew:
ntzh completion zsh > "$(brew --prefix)/share/zsh/site-functions/_ntzh"
```

Restart the shell (`exec zsh`) and tab-complete on `ntzh `.

### bash / fish / powershell

```sh
ntzh completion bash --help
ntzh completion fish --help
ntzh completion powershell --help
```

Each subcommand prints shell-specific install instructions.

## Development

```sh
make test       # go test ./...
make build      # build ./ntzh
make lint       # golangci-lint run
```

Project layout:

```
cmd/ntzh/          # main entrypoint
internal/api/      # arpc HTTP client + typed wrappers
internal/auth/     # credential store (bearer, service account)
internal/cli/      # cobra command tree
internal/config/   # config file + env resolution
internal/output/   # TOON, table & JSON printers
```

## License

[MIT](LICENSE)
