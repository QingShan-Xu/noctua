# AGENTS.md

Instructions for AI coding agents working in this repository.

## Repeat mistakes

When a check in `internal/guard` fails, its message names the fix: follow it
rather than adding an exemption. When you find a mistake that has happened
before, add a mechanism for it as described in
[Preventing repeat mistakes](.github/CONTRIBUTING.md#preventing-repeat-mistakes),
and show the check failing on the old mistake.

## Documentation privacy

These rules apply to every file in the repository and to issue, PR and commit
text. Treat anything committed as public forever: deleting it later does not
remove it from history, forks or tags.

### Rules

- **No absolute local paths.** Never write a path from your machine: no drive
  letters (`<drive>:\...`), no `/Users/<name>` or `/home/<name>`, no Git Bash or
  WSL drive paths (`/d/...`, `/mnt/d/...`), no temp or config directories. Use a
  repository-relative path (`internal/zlib/eapi.go`), a link to the upstream
  project, or a placeholder such as `<temp-dir>`, `<jadx-dir>`,
  `<crush-checkout>` or `<claude-config-dir>`. Generic forms such as
  `~/.config/zlib/` and `C:\Users\<name>` are fine.
- **Reserved names in examples.** Domains from RFC 2606/6761 (`example.com`,
  `.example`, `.test`, `.invalid`), IPs from RFC 5737 (`192.0.2.0/24`,
  `198.51.100.0/24`, `203.0.113.0/24`) or `127.0.0.1`, and placeholder accounts
  (`you`, `user`, `test`). Kindle examples may use `reader@kindle.com`.
- **No personal or environment details.** No OS usernames, real names, personal
  email addresses, hostnames, internal IPs, machine-specific environment
  variable values or local tool setups.
- **No credentials.** Never record `remix_userid`/`remix_userkey` values,
  passwords, SMTP passwords, Cookie headers, session files, tokens, signed
  download URLs or constants extracted from third-party apps. Show the field
  name and a placeholder (`remix_userkey=<key>`). Test fixtures use obviously
  fake values (`FAKE-KEY`, `fixture`), never real ones.
- **Research docs carry technical content only.** No analysis dates, session
  narrative ("this round", "the user provided", "at the time"), branch history
  or tool chatter. Identify sources by version, revision or checksum, and keep
  statements about the codebase true for the current code.
- **Measurements describe shape, not content.** When a doc records live
  responses, keep status codes, key names and counts; leave out account data,
  book titles, raw bodies and download links.

### When something leaks

1. **Credential** (session key, password, token): treat it as compromised.
   Ask the owner to revoke it (log out of Z-Library sessions, change the
   password) first; removing it from the repository comes second.
2. **Fix the current files** before committing.
3. **History** is rewritten only with the maintainer's explicit approval
   (`git filter-repo`, then a force push that also moves tags). For a
   non-credential finding the maintainer chooses not to rewrite, add its
   fingerprint to `.gitleaksignore` with a comment. Never ignore a credential.
