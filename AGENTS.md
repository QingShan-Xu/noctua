# AGENTS.md

Instructions for AI coding agents working in this repository.

## Guard tests

When a check in `internal/guard` or `core/plugin/boundary_test.go` fails, follow
the fix named by the test rather than adding an exemption. When fixing a
repeated bug or boundary violation, add a regression or guard test and verify
that it fails before the fix.

## Documentation privacy

These rules apply to every file in the repository and to issue, PR and commit
text. Treat anything committed as public forever: deleting it later does not
remove it from history, forks or tags.

### Rules

- **No absolute local paths.** Never write a path from your machine: no drive
  letters (`<drive>:\...`), no `/Users/<name>` or `/home/<name>`, no Git Bash or
  WSL drive paths (`/d/...`, `/mnt/d/...`), no temp or config directories. Use a
  repository-relative path (`core/server/server.go`), a link to the upstream
  project, or a placeholder such as `<temp-dir>` or `<output-directory>`.
  Generic forms such as `~/.config/noctua/` and `C:\Users\<name>` are fine.
- **Reserved names in examples.** Domains from RFC 2606/6761 (`example.com`,
  `.example`, `.test`, `.invalid`), IPs from RFC 5737 (`192.0.2.0/24`,
  `198.51.100.0/24`, `203.0.113.0/24`) or `127.0.0.1`, and placeholder accounts
  (`you`, `user`, `test`). Kindle examples may use `reader@kindle.com`.
- **No personal or environment details.** No OS usernames, real names, personal
  email addresses, hostnames, internal IPs, machine-specific environment
  variable values or local tool setups.
- **No credentials.** Never record session keys, passwords, SMTP passwords,
  Cookie headers, API keys, bearer tokens, signed download URLs or constants
  extracted from third-party apps. Show the field name and a placeholder
  (`NOCTUA_TOKEN=<token>`). Test fixtures use obviously fake values (`FAKE-KEY`,
  `fixture`), never real ones.
- **Technical docs carry technical content only.** No analysis dates, session
  narrative, branch history or tool chatter. Keep statements about the codebase
  true for the current code.
- **Measurements describe shape, not content.** When recording responses, keep
  status codes, key names and counts; leave out account data, private titles,
  raw bodies and download links.

### When something leaks

1. **Credential** (session key, password, token): treat it as compromised.
   Revoke or rotate it first; removing it from the repository comes second.
2. **Fix the current files** before committing.
3. **History** is rewritten only with explicit maintainer approval.
