<h1 align="center">aisync</h1>
<p align="center">
    <a href="https://github.com/rios0rios0/aisync/releases/latest">
        <img src="https://img.shields.io/github/release/rios0rios0/aisync.svg?style=for-the-badge&logo=github" alt="Latest Release"/></a>
    <a href="https://github.com/rios0rios0/aisync/blob/main/LICENSE">
        <img src="https://img.shields.io/github/license/rios0rios0/aisync.svg?style=for-the-badge&logo=github" alt="License"/></a>
    <a href="https://github.com/rios0rios0/aisync/actions/workflows/default.yaml">
        <img src="https://img.shields.io/github/actions/workflow/status/rios0rios0/aisync/default.yaml?branch=main&style=for-the-badge&logo=github" alt="Build Status"/></a>
</p>

Sync AI coding assistant configurations across devices. Pull shared rules from community sources, push personal configs via Git, encrypt sensitive data with age.

## Features

- **30+ AI tools**: Claude Code, Cursor, Copilot, Codex, Gemini CLI, Windsurf, Cline, Roo Code, and [25+ more](#supported-ai-tools)
- **Cross-device sync**: Git-backed, no cloud dependency, no SaaS subscription
- **External sources**: Pull shared rules from any public Git repository (tarball-only, zero API calls)
- **Shared/personal split**: Enforced namespaces — shared rules from sources, personal rules across devices
- **Age encryption**: Memories, MCP configs, and bundle contents encrypted at rest with HMAC-keyed filenames (closes the SHA-256 confirmation oracle on bundle names) and power-of-2 size-bucket padding (defeats traffic analysis on the public-clone view)
- **File watching**: Real-time change detection with fsnotify + polling fallback for Termux
- **Three-way sync**: A change on one device is applied on the others, a deletion propagates, and a file changed on two devices opens a conflict review with a colored diff and when and where each side last changed
- **Diff preview**: `aisync diff` shows a unified diff for every file that differs between this device and the sync repo, like `chezmoi diff`
- **Light conversation sync**: Recent conversations (and project memories) travel through a branch that only ever holds the current snapshot, so the repo stays the size of what you sync instead of growing with every session
- **Secret scanning**: 15 regex patterns block accidental credential leaks before push
- **Atomic apply**: Two-phase commit with journal prevents partial updates
- **Self-update**: Single binary, updates from GitHub Releases via `aisync self-update`, which checks each release's checksums and build provenance before installing it

## Quick Start

```bash
# Install
go install github.com/rios0rios0/aisync/cmd/aisync@latest

# Initialize a new aifiles repo
aisync init

# Generate a post-quantum age encryption key
aisync key generate

# Add the engineering guide as an external source
aisync source add guide --source-repo rios0rios0/guide --branch generated

# Pull shared rules into ~/.claude/, ~/.cursor/, ~/.codex/, etc.
aisync pull

# Check status
aisync status
```

### Restore on a new device

```bash
# Clone your existing aifiles repo (convention: <github-user>/aifiles)
aisync init rios0rios0

# Or with a full URL
aisync init --remote-url git@github.com:rios0rios0/aifiles.git --key ~/.config/aisync/key.txt

# Then preview before anything is written locally
aisync diff
```

Every device must use the same age identity: import the original key with `--key` (or `aisync key import-from-op` when it lives in 1Password) instead of generating a new one, or the encrypted files in the repo cannot be read.

If your SSH keys live in an agent (1Password, Windows `ssh.exe`, a hardware key) rather than in `~/.ssh/id_*` files, pass `--use-system-git` so git uses your SSH configuration, and set `sync.use_system_git: true` in `config.yaml` to make it the default for that repo.

### Upgrade scaffolding on an existing repo

If your aifiles repo was initialized before recent template changes (for example, before the comprehensive `.aisyncencrypt` patterns or the `**/.gitignore` exclusion in `.aisyncignore` were added), refresh the scaffolding files in place:

```bash
# Overwrites .gitignore, .aisyncignore, and .aisyncencrypt with current templates.
# config.yaml, repo content, and Git state are left untouched.
aisync init --refresh-scaffolding
```

Local edits to those three files are overwritten — review the changes with `git diff` before committing. Custom additions should be saved externally and reapplied after the refresh.

## The `aifiles` Convention

Like chezmoi expects a `dotfiles` repo, aisync expects an `aifiles` repo:

| Aspect | chezmoi | aisync |
|--------|---------|--------|
| Repo name | `dotfiles` | `aifiles` |
| Local clone | `~/.local/share/chezmoi/` | `~/.config/aisync/repo/` |
| Shorthand | `chezmoi init <user>` | `aisync init <user>` |

The `aifiles` repo **can** be public — bundle contents (memories, project history, MCP configs, local settings) are age-encrypted, bundle filenames are HMAC-derived from the device's identity (so guessed project names can't be confirmed against the public-clone view), and bundle ciphertext is padded to fixed power-of-2 size buckets (so file sizes don't profile per-project activity). What still rides as plaintext: rules, agents, commands, hooks, scripts, and skills under `personal/<tool>/` — review those before flipping visibility, or add `personal/**` to `.aisyncencrypt` to store every personal file encrypted. Plaintext files already in the repo that match a pattern are encrypted in place on the next push or sync.

## Usage

### Daily Workflow

```bash
aisync diff          # See what differs from the sync repo, as unified diffs
aisync sync          # Pull shared rules, then reconcile personal files both ways and push
aisync watch         # Monitor for changes in real-time
aisync watch --auto-push  # Auto-push after 60s debounce
```

### How Personal Files Are Merged

Each device records, per file, the content it last synced (in the tool's `.aisync-manifest.json`). Comparing both sides with that record is what tells "changed here" from "changed there":

| Situation | What happens |
|-----------|--------------|
| Changed (or new) on this device only | Sent to the repo |
| Changed (or new) in the repo only | Applied on this device |
| Deleted on one side, unchanged on the other | Deleted on the other side too |
| Changed on both sides, or deleted on one and changed on the other | **Conflict**: you decide |

For each conflict, aisync shows when this device's copy last changed and when (and in which commit) the repo copy did, which side is newer, and lets you open the diff before choosing: keep this machine's version, take the repo's, skip it until the next sync, apply your answer to all remaining conflicts, or quit without changing anything. Nothing is written until every conflict has an answer.

Without a terminal (scripts, `watch`), conflicts are skipped and reported, never overwritten. To resolve them unattended, pass `--prefer local`, `--prefer remote`, or `--prefer newer` to `sync`, `push`, or `pull`.

A device's first sync has no record yet, so every file that differs is a conflict. Run `aisync diff` (or `aisync sync --dry-run`) first, then `aisync sync` and answer each one, or `aisync sync --prefer local` to publish this device's versions.

`push` sends only outgoing changes and `pull` applies only incoming ones; `sync` does both in a single pass, so each conflict is asked about once.

A personal file that aisync cannot read is never taken for a deleted one. It is left alone on that device, so it is not pushed, pulled, or deleted on either side, and a warning names it when the repo holds a copy. This applies to:

- files in a linked folder (a symlink, or a junction on Windows) inside a tool's directory
- a linked file, unless the link is relative and leads to a file inside the tool's directory
- files aisync has no permission to read

Replace the link with a real folder or file, or fix the permissions, to sync them. The tool's directory itself may be a link, and files from external sources are still written to a linked folder.

It works the other way round too: when the copy in the sync repo cannot be read or decrypted, the local file is left alone. Conversations and memories follow the same rules.

### Syncing Conversations

To resume conversations on another machine, add a `transcripts` block to the tool in `config.yaml`. For Claude Code, this syncs each conversation's main transcript and the project memories, but not subagent logs, tool outputs, todos, or shell snapshots:

```yaml
tools:
  claude:
    path: '~/.claude'
    enabled: true
    transcripts:
      dir: 'projects'            # tool-relative directory holding the conversations
      logs: ['*/*.jsonl']        # append-only conversation logs
      files: ['*/memory/**']     # other files, merged like personal files, never expire
      max_age: '14d'             # conversations idle for longer leave the snapshot
```

Conversations live on a separate branch (`transcripts`, or `sync.transcripts_branch`) that only ever holds the current snapshot: each sync replaces it with one commit instead of adding history, so the repository stays the size of the conversations in the window. Every file is compressed and age-encrypted, its name is an HMAC of its path (project names never appear), and only conversations that changed are uploaded. Publishing uses `--force-with-lease`; if another device published first, aisync fetches and merges again instead of overwriting it.

Merging works like personal files, with two rules for logs: a conversation continued on one device simply grows, so the copy that contains the other wins without asking; and a conversation untouched on every device for longer than `max_age` leaves the snapshot (it stays on disk wherever it is). Pulled conversations keep their original modification time, so `claude --resume` and Claude Code's own cleanup see their real age.

Conversation sync uses the system `git` binary and needs encryption recipients; it never publishes plaintext.

### Per-Device Exclusions

`config.yaml`, `.aisyncignore` and `.aisyncencrypt` are committed, so every device reads the same ones. When one device needs its own copy of a file every other device shares, list it in `~/.config/aisync/exclude` (`%APPDATA%\aisync\exclude` on Windows, or the file `AISYNC_EXCLUDE_FILE` names). It sits beside `key.txt`, outside the sync repo, so it is never committed or synced.

Each line is `<tool>/<path>`: the path is relative to the tool's directory and uses the allowlist's patterns (`**` crosses directories, a trailing `/` names a directory at any depth, a bare name is the file at the tool root), and `*` as the tool means every tool. Blank lines and lines starting with `#` are ignored. A phone running Claude Code in Termux, for example, keeps its own settings and environment notes:

```text
# Linux's status line forks bash on every redraw, and its hooks call /usr/bin/python3
claude/settings.json
# environment notes written for WSL
claude/rules/environment.md
opencode/rules/environment.md
```

An excluded path is out of scope on that device in both directions: `pull` never writes or deletes it there, `push` and `sync` never write or delete the repo copy, it is never a conflict, and `diff` and `status` leave it out (`status` names the exclude file). Every other device goes on syncing it. Conversation files match as `<tool>/<transcripts dir>/<path>`, so `claude/projects/**/*.jsonl` keeps conversation logs off a device while its project memories still sync. Deleting a line resumes the merge from the version this device last synced: a change made meanwhile on one side is applied, and changes on both sides are a conflict. Bundles ignore the file.

An exclude file that exists but cannot be read stops `pull`, `push` and `sync` before they write to a tool directory or commit anything, rather than letting them run as if nothing were excluded.

### Source Management

```bash
aisync source add guide --source-repo rios0rios0/guide --branch generated
aisync source add ecc --source-repo affaan-m/everything-claude-code --branch main
aisync source pin ecc --ref v2.1.0
aisync source list
aisync source update
aisync source remove ecc
```

### Encryption

```bash
aisync key generate          # Create a post-quantum age key pair (--classic for X25519)
aisync key export            # Print public key
aisync key add-recipient <pubkey>  # Multi-device decryption
aisync key import <path>     # Import existing key
aisync key import-from-op    # Import existing key from a 1Password item via the op CLI
aisync key rekey --new-key <file>  # Re-encrypt the repo to a new key and switch this device to it
```

`aisync key generate` and `aisync init` make a post-quantum key: hybrid ML-KEM-768 + X25519, an `age1pq1...` recipient and an `AGE-SECRET-KEY-PQ-1...` identity, the kind `age-keygen` makes by default since age v1.4.0. `--classic` makes a classic X25519 key instead, which a future quantum computer could decrypt. age refuses to encrypt one file to both kinds, so `encryption.recipients` holds one kind: `generate`, `import`, `import-from-op` and `add-recipient` refuse a key of the other kind before writing anything. To move a repo of classic keys to post-quantum ones, make a key with `age-keygen` on each device and run `aisync key rekey --new-key <file>` (see [Moving to a new key](#moving-to-a-new-key)).

aisync honours `AGE_PQC_REQUIRED` as the `age` command does since v1.4.0, wherever it encrypts, decrypts, makes or adds a key:

| `AGE_PQC_REQUIRED` | What aisync refuses |
|--------------------|---------------------|
| unset, empty or `ALLOW_INSECURE` | nothing |
| `ALLOW_ONLY_DECRYPT` | encrypting to a classic recipient, and making or adding a classic key (`--classic`, `key import`, `import-from-op`, `add-recipient`); it still decrypts what was encrypted to one |
| `YES` | the same, and decrypting what was encrypted to a classic key, or cloning with a classic identity (`init --key`, 1Password) |

Any other value is an error.

To use `import-from-op`, add an `encryption.op` block to `config.yaml`:

```yaml
encryption:
  identity: '~/.config/aisync/key.txt'
  recipients: [...]
  op:
    enabled: true
    vault: 'Personal'
    item: 'aisync.age'   # optional; defaults to "aisync.age"
```

The 1Password item must expose the age identity (`AGE-SECRET-KEY-1...`, or `AGE-SECRET-KEY-PQ-1...` for a post-quantum key) in a field labelled `private key`. Authentication (biometric, SSH agent, or service-account token) is delegated entirely to `op` — aisync never sees the master password.

#### Moving to a new key

`aisync key rekey --new-key <file>` moves the whole sync repo from the key in `encryption.identity` (or the one `--old-key <file>` names) to another one:

- every encrypted file is decrypted and encrypted to the new recipients: the personal files, the bundles, the forbidden-terms list and the conversations on the transcripts branch; bundles and conversations get the names the new key gives them, since their names are derived from the key;
- `encryption.recipients` lists the new key's recipient instead of the old one's, or exactly the recipients given with `--recipient` (repeatable; the new key's is always among them);
- the change is committed as encryption-only and pushed, and the transcripts branch is published again;
- this device's identity file is replaced by the new key, and the old one is kept beside it as `<file>.old-<UTC time>`.

Nothing is written until every encrypted file opens with one of the two keys, and the clone must have no uncommitted changes other than those of an earlier re-key to the same key: a run that stops midway leaves the repo in a state the next run finishes. It pulls first, and `--dry-run` reports what it would change. age refuses to encrypt one file to both post-quantum and classic keys, so moving to a post-quantum key while another device's classic recipient is configured fails: pass every device's new recipient with `--recipient`. Under `AGE_PQC_REQUIRED=YES` a re-key from a classic key is refused, since it would have to decrypt classic files: run it as `AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT aisync key rekey --new-key <file>`.

Every other device needs the new key in its identity file (or in the 1Password item `import-from-op` reads) and an aisync release that has `key rekey`, whose pull knows a bundle stored under its new name, before it syncs again. Until then its pulls leave every file they cannot decrypt alone, and it must not push or sync: it would store its bundles under the names the old key gives them, beside the re-encrypted ones. Git keeps every earlier ciphertext in the repo's history, which the old key still opens: rotate whatever the old key must no longer reach.

### Diagnostics

```bash
aisync status     # Sync state, managed files, personal files to push or pull, sources (offline indicator if unreachable)
aisync diff       # Preview what would change (interactive TUI viewer when TTY)
aisync doctor     # Check config, git, age key, tools, sources, git connectivity
aisync device list
```

### Advanced Options

```bash
# Use system git instead of built-in go-git (SSH agents, credential helpers, Git LFS)
aisync pull --use-system-git
# ...or make it permanent for this repo in config.yaml:
#   sync:
#     use_system_git: true

# Resolve personal-file conflicts without prompting
aisync sync --prefer newer

# Add source from a specific subdirectory
aisync source add mytools --source-repo org/repo --branch main --path tools/claude

# Import source definition from a URL
aisync source add --from-url https://example.com/aisync-source.yaml

# Configure polling interval for Android/Termux
aisync watch --polling-interval 15s --auto-push
```

### Encryption Filters

New repos created with `aisync init` are automatically configured with git clean/smudge filters for transparent age encryption. Files matching `.aisyncencrypt` patterns are encrypted on `git add` and decrypted on `git checkout`. This works with `--use-system-git`; with built-in go-git, encryption is handled during push/pull.

### Install Script

Besides `go install`, a script installs the latest release's binary for your platform into `~/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/rios0rios0/aisync/main/install.sh | sh
```

It takes `--version <version>` to pin a release, `--install-dir <dir>` for somewhere other than `~/.local/bin`, `--force` to reinstall, `--dry-run` to see what it would do, and `--attestation <mode>` to set how strictly it checks the build provenance.

The script finds the latest release on github.com instead of the GitHub API, so it needs no token, and it installs the archive only when its SHA-256 matches the `checksums.txt` published with the release. From `2.3.0` on, every release archive also carries a GitHub artifact attestation, signed by the shared Go binary workflow of [rios0rios0/pipelines](https://github.com/rios0rios0/pipelines) that built it, and the release publishes it as `attestation.jsonl`. When the [GitHub CLI](https://cli.github.com/) (`2.51.0` or later) is installed, the script runs `gh attestation verify` on the archive with that file, after the checksum, with no token and no request to the GitHub API, and installs nothing unless it proves that this workflow built the archive from `rios0rios0/aisync` on a GitHub-hosted runner. With such a `gh`, the script refuses a release from `2.3.0` on whose `attestation.jsonl` cannot be downloaded, in every mode but `skip`, unless `gh` holds a token for github.com (`gh auth login` or `GH_TOKEN`) to fetch the attestation from the API instead.

`--attestation` (or `AISYNC_ATTESTATION`) sets what happens when the script cannot verify the archive:

- `auto` (the default) warns and relies on the checksum alone when `gh` is missing or older than `2.51.0`, and for a release older than `2.3.0` named with `--version`, which carries no attestation. The latest release is never exempted for its age; without a token, though, one older than `2.3.0` is installed on its checksum alone, which `require` refuses.
- `require` fails in each of those cases instead, before downloading the archive.
- `skip` never verifies the attestation.

### Self-Update

```bash
aisync self-update            # install the latest release, after asking
aisync self-update --force    # install it without asking
aisync self-update --dry-run  # only show what would be installed
```

From `2.3.0` on, `aisync self-update` verifies the release it installs. It checks the archive's SHA-256 against the release's `checksums.txt` and the digest GitHub reports, and then has `gh attestation verify` prove its build provenance: from the release's `attestation.jsonl` with no token, or through the API when `gh` holds one. `AISYNC_ATTESTATION` sets what happens when `gh` cannot verify the archive: `auto`, the default, warns and relies on the digests alone when `gh` is missing or older than `2.51.0`, `require` refuses, and `skip` never verifies. A release from `2.3.0` on whose `attestation.jsonl` cannot be downloaded is refused when `gh` holds no token, in `auto` too. An archive `gh` does not verify is never installed, and every refusal leaves the running binary untouched.

## Recommended External Sources

| Source | Repository | Branch | Description |
|--------|-----------|--------|-------------|
| **Guide** | `rios0rios0/guide` | `generated` | 14 engineering standard rules, 7 agents, 8 commands, 5 skills |
| **Agents** | `wshobson/agents` | `main` | 112+ specialized agents (docs, TDD, CI/CD) |
| **Everything Claude Code** | `affaan-m/everything-claude-code` | `main` | Anthropic Hackathon winner. 28 agents, 125 skills, 60 commands |
| **Power Platform** | `microsoft/power-platform-skills` | `main` | Official Microsoft Power Platform plugins |
| **HVE Core** | `microsoft/hve-core` | `main` | 49 agents, 102 instructions, 63 prompts, 11 skills |

```bash
aisync source add guide --source-repo rios0rios0/guide --branch generated
aisync source add agents --source-repo wshobson/agents --branch main
aisync source add ecc --source-repo affaan-m/everything-claude-code --branch main
aisync source add power-platform --source-repo microsoft/power-platform-skills --branch main
aisync source add hve-core --source-repo microsoft/hve-core --branch main
aisync pull
```

## Supported AI Tools

### Tier 1 (full support)

Claude Code, Cursor, GitHub Copilot (IDE + CLI), Codex CLI, Gemini CLI, Windsurf

### Tier 2 (extended support)

Cline, Roo Code, Continue.dev, Aider, Zed, Trae, Warp, Amazon Q Developer, Amp, Junie, Kilo Code, Goose

### Tier 3 (community support)

OpenCode, OpenClaw, Antigravity, Kiro, Factory/Droid, Augment Code, Tabnine, Qwen Code, Rovo Dev, deepagents, Replit, Blackbox AI, JetBrains AI

New tools are added by editing `config.yaml` — aisync treats all files as opaque blobs.

## How aisync Compares

| Feature | **aisync** | memoir.sh | memories.sh | claude-brain | chezmoi | ai-rules-sync | skillshare | rulesync |
|---------|-----------|-----------|-------------|--------------|---------|---------------|------------|----------|
| **Open source (fully)** | Yes (MIT) | CLI only | CLI only | Yes (MIT) | Yes (MIT) | Yes | Yes (MIT) | Yes (MIT) |
| **No cloud dependency** | Yes (Git) | No ($15-29/mo) | No ($15-25/mo) | Yes (Git) | Yes (Git) | Yes (Git) | Yes | Yes |
| **AI tools supported** | 30+ | 11 | 19 | 1 | N/A | 31 | 55+ | 24 |
| **Cross-device sync** | Yes | Yes (paid) | Yes (paid) | Yes | Yes | No | No | No |
| **External source pull** | Yes | No | No | No | Yes | Yes | Yes | Yes |
| **Encryption (at rest)** | Yes (age) | Yes (AES) | Yes | Yes (age) | Yes | No | No | No |
| **File watching** | Yes | No | No | No | No | No | No | No |
| **Diff preview** | Yes | Yes | Yes | No | Yes | No | No | No |
| **Secret scanning** | Yes | Yes | No | No | No | No | Yes | No |
| **Shared/personal split** | Yes | Profiles (paid) | Profiles (paid) | Yes | Manual | Yes | No | No |
| **Scoped to AI tools** | Yes | Yes | Yes | Yes | No | Yes | Yes | Yes |
| **Atomic apply** | Yes (journal) | No | No | No | No | No | No | No |
| **Offline support** | Yes | No | No | Yes | Yes | N/A | N/A | N/A |

### When to Use Each Tool

| If you need... | Use |
|----------------|-----|
| Sync AI configs across devices + pull shared rules | **aisync** |
| MCP-based persistent memory with cloud backup | **memoir.sh** or **memories.sh** |
| Semantic merge of Claude Code memory using LLM | **claude-brain** |
| General-purpose dotfile management | **chezmoi** |
| Distribute rules on the same machine via symlinks | **ai-rules-sync** or **skillshare** |
| Generate tool-specific rules from a unified source | **rulesync** |
| Claude Code native plugin distribution | **Claude Code Plugin Marketplace** |

aisync is **complementary** to the Claude Code Plugin Marketplace — plugins cannot distribute rules (`.claude/rules/*.md`), which is aisync's core value.

## Why Not chezmoi?

aisync is heavily inspired by chezmoi — Git-backed sync, age encryption, diff previews, external source fetching. But chezmoi solves a **different problem**.

| Concern | chezmoi | aisync |
|---------|---------|--------|
| **Scope** | Entire `$HOME` | Only AI tool directories |
| **Shared vs personal** | Manual (no enforcement) | Enforced namespaces (`shared/`, `personal/`) |
| **Multi-source aggregation** | `.chezmoiexternal.toml` (fragile at scale) | First-class with ordering, conflict detection, provenance |
| **Merge strategies** | Generic 3-way text merge | AI-tool-aware (hooks concat, settings deep merge) |
| **File watching** | Declined ([issue #752](https://github.com/twpayne/chezmoi/issues/752)) | Built-in (fsnotify + polling fallback) |
| **User prerequisite** | Full chezmoi installation | Single binary, one config file |

**Use chezmoi for your dotfiles. Use aisync for your AI tools.** Add `~/.claude/`, `~/.cursor/`, `~/.codex/`, `~/.gemini/` to `.chezmoiignore` and let aisync manage those directories.

The home-level instruction files are the exception, and they stay with your dotfiles manager: aisync never syncs a `CLAUDE.md` or `AGENTS.md` at a tool's root (`~/.claude/CLAUDE.md`, `~/.codex/AGENTS.md`), so chezmoi can render one per machine without aisync overwriting, resurrecting or duplicating it. Copies synced by an earlier version stay where they are, on each device and in `personal/<tool>/`, and `aisync push` lists the repo's with the `git rm` command that removes them. To sync one anyway, add it to the tool's `extra_allowlist` in `config.yaml` (`extra_allowlist: ['CLAUDE.md']`); it is then copied whole, like any other file.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## License

[MIT](LICENSE)
