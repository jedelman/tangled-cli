# tangled-cli

A CLI for [Tangled](https://tangled.org) — the AT Protocol-based decentralized git platform.

## Install

```sh
git clone https://tangled.org/edelmanja.bsky.social/tangled-cli
cd tangled-cli
go install .
```

Or build directly:
```sh
go build -o tangled-cli .
```

## Usage

```sh
# Authenticate (opens browser for OAuth PKCE)
tangled-cli login edelmanja.bsky.social

# Check who you're logged in as
tangled-cli whoami

# Create a repository
tangled-cli repo create my-project
tangled-cli repo create my-project -d "A great project" --private

# List your repos
tangled-cli repo list

# List someone else's repos
tangled-cli repo list --user someone.bsky.social

# Rename a repo
tangled-cli repo rename old-name new-name

# Delete a repo
tangled-cli repo delete my-project
tangled-cli repo delete my-project --yes   # skip confirmation

# Logout
tangled-cli logout
```

## Configuration

Credentials are stored in `~/.config/tangled-cli/config.json` (mode 0600).

## ⚠️ API Endpoint Notes

The Tangled API is not officially documented yet. The following endpoints are inferred
from the open-source appview code and may need adjustment:

| Operation      | Assumed endpoint              | Notes |
|---------------|-------------------------------|-------|
| Create repo   | `POST /repo/new`              | Verify with browser DevTools on tangled.org |
| List repos    | `GET /{handle}/repos`         | May return HTML — check Accept header behavior |
| Delete repo   | `POST /{handle}/{repo}/delete`| May require CSRF token |
| Rename repo   | `POST /{handle}/{repo}/settings` | Check field names in the settings form |

**To validate endpoints:** Open tangled.org in your browser, open DevTools → Network tab,
perform each action, and compare the actual requests to what's in `internal/api/client.go`.

## Architecture

```
tangled-cli
├── cmd/          Cobra CLI commands
│   ├── root.go   Root command + Execute()
│   ├── login.go  login / logout / whoami
│   └── repo.go   repo create/list/delete/rename
└── internal/
    ├── auth/     AT Protocol OAuth PKCE flow
    │   └── oauth.go
    ├── api/      Tangled appview HTTP client
    │   └── client.go
    └── config/   Config persistence
        └── config.go
```

## Roadmap

- [ ] `repo create` — validate exact API endpoint
- [ ] `repo list` — may need HTML scraping if no JSON API
- [ ] `pr create` — create a pull request (patch-based or fork-based)
- [ ] `pr list` — list open pull requests
- [ ] `issue create` — create an issue (writes AT record to PDS directly)
- [ ] `issue list` — list issues
- [ ] `spindle status` — check CI pipeline status
- [ ] `clone` — shorthand for `git clone git@tangled.org:{handle}/{repo}`
