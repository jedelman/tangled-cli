# Tangled CLI Architecture

## 1. Project Overview

**Project Name:** Tangled CLI
**Project Type:** Command-line interface for the AT Protocol-based decentralized code hosting platform
**Core Functionality:** CLI for interacting with tangled.org - supports repository management (knots), SSH keys, CI/CD pipelines (spindles), and webhooks.

## 2. Technology Stack

- **Language:** Go 1.21+
- **Protocol:** AT Protocol (XRPC)
- **Authentication:** OAuth 2.0 with AT Protocol (DID-based identity)

## 3. Feature Specification

### 3.1 Authentication

- **Login:** `tangled auth login [--pds <pds-url>]` - OAuth2 flow with AT Protocol PDS
- **Logout:** `tangled auth logout` - Clear stored session
- **Whoami:** `tangled auth whoami` - Display current user info (DID, handle)

### 3.2 SSH Keys

- **Add SSH Key:** Add public key via web UI (settings → keys)
- **SSH Config:** Configure `~/.ssh/config` for Tangled connections

### 3.3 Repository Management (Knots)

- **Create Repository:** `tangled repo create <name> [--description <desc>]`
- **Clone Repository:** `tangled repo clone <repo> [directory]` - Clone via git
- **Push:** `git push -u origin <branch>`
- **Migrate:** Change remote URL from GitHub/GitLab to Tangled
- **Mirror:** Configure multiple push remotes for simultaneous forges

### 3.4 Spindles (CI/CD)

Spindles are CI/CD pipelines defined in `.tangled/workflows/` using YAML.

#### Workflow Structure

```yaml
# .tangled/workflows/build.yml

when:
  - event: ["push", "manual"]
    branch: ["main", "develop"]
  - event: ["pull_request"]
    branch: ["main"]

engine: "nixery"

clone:
  skip: false
  depth: 1
  submodules: false

dependencies:
  nixpkgs:
    - nodejs
    - go

environment:
  GOOS: "linux"
  GOARCH: "arm64"

steps:
  - name: "Build"
    command: "go build"
```

#### Trigger Events

| Event | Description |
|-------|-------------|
| `push` | Runs on commit push to specified branches/tags |
| `pull_request` | Runs on PR creation or updates |
| `manual` | Can be triggered manually |

#### Environment Variables

| Variable | Description |
|----------|-------------|
| `CI` | Always `true` in CI |
| `TANGLED_PIPELINE_ID` | AT URI of current pipeline |
| `TANGLED_REPO_KNOT` | Repository's knot hostname |
| `TANGLED_REPO_DID` | DID of repository owner |
| `TANGLED_REPO_NAME` | Repository name |
| `TANGLED_REPO_DEFAULT_BRANCH` | Default branch |
| `TANGLED_REPO_URL` | Full repository URL |
| `TANGLED_REF` | Full git reference (push only) |
| `TANGLED_SHA` | Commit SHA (push only) |
| `TANGLED_PR_SOURCE_BRANCH` | PR source branch (PR only) |
| `TANGLED_PR_TARGET_BRANCH` | PR target branch (PR only) |

#### CLI Commands

- **List Spindles:** `tangled spindle list`
- **View Spindle:** `tangled spindle view <spindle-did>`
- **Trigger Run:** `tangled spindle run <repo> [--ref <ref>]`
- **View Runs:** `tangled spindle runs <repo>`
- **View Logs:** `tangled spindle logs <repo> <run-id>`

### 3.5 Webhooks

Webhooks send HTTP POST notifications when events occur.

#### Configuration

- **Payload URL:** Endpoint receiving webhook POST
- **Secret:** Optional HMAC-SHA256 verification key
- **Events:** Currently `push` events only

#### Push Payload

```json
{
  "after": "7b320e5cbee2734071e4310c1d9ae401d8f6cab5",
  "before": "c04ddf64eddc90e4e2a9846ba3b43e67a0e2865e",
  "pusher": { "did": "did:plc:hwevmowznbiukdf6uk5dwrrq" },
  "ref": "refs/heads/main",
  "repository": {
    "clone_url": "https://tangled.org/did:plc:xxx/repo",
    "full_name": "did:plc:xxx/repo",
    "html_url": "https://tangled.org/did:plc:xxx/repo",
    "ssh_url": "ssh://git@tangled.org/did:plc:xxx/repo"
  }
}
```

#### HTTP Headers

- `Content-Type: application/json`
- `X-Tangled-Event: push`
- `X-Tangled-Hook-ID: <webhook-id>`
- `X-Tangled-Delivery: <uuid>`
- `X-Tangled-Signature-256: sha256=<hmac>`

#### CLI Commands

- **List Webhooks:** `tangled webhook list <repo>`
- **Create Webhook:** `tangled webhook create <repo> <url> [--events push] [--secret <secret>]`
- **Delete Webhook:** `tangled webhook delete <repo> <webhook-id>`

### 3.6 General Commands

- **Help:** `tangled help [command]`
- **Version:** `tangled version`
- **Status:** `tangled status` - Check API connectivity

## 4. Self-Hosting

### Knot (Repository Server)

- NixOS module or Docker
- Requires: SSH, Git user, reverse proxy
- Environment: `KNOT_REPO_SCAN_PATH`, `KNOT_SERVER_HOSTNAME`, `APPVIEW_ENDPOINT`, `KNOT_SERVER_OWNER`

### Spindle (CI Runner)

- Docker-based execution
- Environment: `SPINDLE_SERVER_HOSTNAME`, `SPINDLE_SERVER_OWNER`, `SPINDLE_PIPELINES_NIXERY`
- Secrets: OpenBao integration for secrets management

## 5. Commit Verification

For commits to be marked as verified on Tangled:

- **Option 1:** Committer email is a verified email on account
- **Option 2:** Committer email set to DID: `git config user.email "did:plc:xxx"`
- **SSH Signing:** `git config --global gpg.format ssh` and `git config --global user.signingkey ~/.ssh/tangled-key`
