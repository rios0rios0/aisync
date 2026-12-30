# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

This file is not edited by hand. Every change writes its own fragment under
`.changes/unreleased/` with [chlog](https://github.com/luizjhonata/chlog), and a release compiles
the pending fragments into a version section here — so two branches each adding an entry no
longer touch the same lines, and a rebase that used to conflict on this file now conflicts on
nothing.

When a new release is proposed:

1. Create a new branch `bump/x.x.x` (this isn't a long-lived branch!!!);
2. The fragments pending under `.changes/unreleased/` are compiled into a version section by `chlog batch auto && chlog merge` (AutoBump does this for you — it reads the fragments directly);
3. Open a Pull Request with the bump version changes targeting the `main` branch;
4. When the Pull Request is merged, a new Git tag must be created using <LINK TO THE PLATFORM TO OPEN THE PULL REQUEST>.

Releases to productive environments should run from a tagged version.
Exceptions are acceptable depending on the circumstances (critical bug fixes that can be cherry-picked, etc.).

## [Unreleased]

## [3.0.2] - 2026-12-30

### Changed

- changed the Go module `dario.cat/mergo` from `v1.0.2` to `v1.1.0`
- changed the Go module `github.com/xo/terminfo` from `v1.3.1` to `v1.4.0`
- changed the Go modules `charm.land/bubbletea/v2` from `v2.4.1` to `v2.4.2`, `charm.land/lipgloss/v2` from `v2.1.1` to `v2.1.2`, `github.com/charmbracelet/ultraviolet` from `v0.0.0-20261216112014-4a8c41abade1` to `v0.0.0-20261229074204-f495e02b24d4` and `github.com/charmbracelet/x/ansi` from `v0.12.2` to `v0.12.4`
- changed the Go modules `github.com/bits-and-blooms/bitset` from `v1.30.1` to `v1.30.3` and `github.com/rios0rios0/cliforge` from `v0.6.0` to `v0.7.0`

## [3.0.1] - 2026-12-23

### Changed

- changed the Go modules `github.com/charmbracelet/x/ansi` from `v0.12.1` to `v0.12.2`, `github.com/lucasb-eyer/go-colorful` from `v1.4.1` to `v1.5.0` and `github.com/mattn/go-runewidth` from `v0.0.33` to `v0.0.34`

## [3.0.0] - 2026-12-21

### Added

- **BREAKING CHANGE:** added support for `AGE_PQC_REQUIRED`, honoured as the `age` command does since v1.4.0 wherever aisync encrypts, decrypts, makes or adds a key: `ALLOW_ONLY_DECRYPT` refuses to encrypt to a classic recipient and to make or add a classic key, `YES` also refuses to decrypt a file encrypted to a classic key, and any value other than those two and `ALLOW_INSECURE` (the default) is an error, so a device that exports `YES` no longer syncs a sync repo of classic keys until `AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT aisync key rekey` moves it to a post-quantum key
- added `.github/CODEOWNERS` naming `@rios0rios0` the code owner of every path, so the code-owner review the default branch requires needs the owner's approval
- added a build provenance check to `install.sh`: when the GitHub CLI (`2.51.0` or later) is installed, `gh attestation verify` must prove, from the `attestation.jsonl` the release publishes, that the shared Go binary workflow of `rios0rios0/pipelines` built the archive from this repository on a GitHub-hosted runner, or nothing is installed; with such a `gh`, a release from `2.3.0` on whose `attestation.jsonl` cannot be downloaded is installed only when `gh` holds a token to verify the archive through the GitHub API, and `--attestation` (or `AISYNC_ATTESTATION`) sets what happens when `gh` cannot verify it: `auto`, the default, warns and relies on the checksum alone, `require` refuses, and `skip` never verifies

### Changed

- **BREAKING CHANGE:** changed `aisync key generate` and `aisync init` to make a post-quantum age key, hybrid ML-KEM-768 + X25519 (an `age1pq1...` recipient), the kind `age-keygen` makes by default since age v1.4.0, instead of a classic X25519 one, which only the new `--classic` flag makes now; since age cannot encrypt one file to both kinds, `key generate`, `key import`, `key import-from-op` and `key add-recipient` refuse a key of the other kind than `encryption.recipients` already holds, before anything is written, so a sync repo of classic keys takes a new device either with `--classic` or after `aisync key rekey` moves it to post-quantum keys
- changed `install.sh` to install the downloaded archive only when its SHA-256 matches the `checksums.txt` published with the release, failing when it does not match, the release publishes no checksums, or no SHA-256 tool is available
- changed the Go module `github.com/bits-and-blooms/bitset` from `v1.30.0` to `v1.30.1`

### Fixed

- fixed `aisync key add-recipient` adding a public key age cannot encrypt to, which failed every later push: it now encrypts a probe to the key first and refuses one that fails
- fixed `install.sh` failing with HTTP 403 when many installs shared one address, such as the jobs of a CI runner pool: it now finds the latest release on github.com instead of the GitHub REST API, whose anonymous limit is 60 requests an hour per address

## [2.3.0] - 2026-12-17

### Added

- added the `id-token: write` and `attestations: write` grants to the CI/CD workflow, so the shared Go binary pipeline attests the build provenance of each release's archives with GitHub artifact attestations, verifiable with `gh attestation verify <archive> --repo rios0rios0/aisync --signer-workflow rios0rios0/pipelines/.github/workflows/go-binary.yaml`
- added the build provenance check to `self-update`: from `2.3.0` on, `aisync self-update` installs a release only once `gh attestation verify` proves that the Go binary workflow of `rios0rios0/pipelines` built it, from the `attestation.jsonl` of the release with no token, or through the GitHub API when `gh` holds one; `AISYNC_ATTESTATION` sets what happens when `gh` cannot verify it

### Changed

- changed the Go module `github.com/rios0rios0/cliforge` from `v0.5.6` to `v0.6.0`
- changed the Go module `golang.org/x/crypto` from `v0.61.0` to `v0.62.0`
- changed the Go modules `charm.land/bubbletea/v2` from `v2.3.0` to `v2.4.1` and `github.com/rios0rios0/cliforge` from `v0.5.5` to `v0.5.6`
- changed the Go modules `github.com/charmbracelet/ultraviolet` from `v0.0.0-20261204153200-39a299002c94` to `v0.0.0-20261216112014-4a8c41abade1` and `github.com/go-git/go-git/v5` from `v5.19.4` to `v5.19.5`

### Fixed

- fixed `make lint`, which golangci-lint `2.16.0` (rios0rios0/pipelines#872) failed on unchanged code: the `0700` mode `aisync` gives a pulled file the sync repository marks executable now states why it needs more than `0600` (gosec G302)

## [2.2.1] - 2026-12-16

### Changed

- changed the Go module `github.com/charmbracelet/x/ansi` from `v0.12.0` to `v0.12.1`

## [2.2.0] - 2026-12-15

### Added

- added `aisync key rekey`, which moves the sync repo to a new age key: it re-encrypts the personal files, bundles, forbidden-terms list and conversations to the new recipients, renames bundles and conversations for the new key, updates `encryption.recipients`, pushes both branches, and switches the device to the new identity, keeping the old one as `<file>.old-<UTC time>`; a run that stops midway is finished by the next one
- added support for post-quantum age keys, which `age-keygen` makes by default since age `v1.4.0`: encryption takes `age1pq1` recipients, and `aisync key export` prints the recipient of a post-quantum identity, so such a key works once imported; `aisync key generate` still makes a classic X25519 key, because age cannot encrypt one file to both kinds

### Changed

- changed the Go modules `charm.land/bubbletea/v2` from `v2.2.0` to `v2.3.0`, `github.com/mattn/go-runewidth` from `v0.0.31` to `v0.0.33`, `github.com/rios0rios0/cliforge` from `v0.5.4` to `v0.5.5`, `golang.org/x/crypto` from `v0.60.0` to `v0.61.0` and `golang.org/x/net` from `v0.63.0` to `v0.65.0`
- changed the Go modules `golang.org/x/sys` from `v0.50.0` to `v0.51.0`, `golang.org/x/term` from `v0.48.0` to `v0.49.0` and `golang.org/x/text` from `v0.44.0` to `v0.45.0`
- changed the Go version from `1.27.4` to `1.27.5`

### Fixed

- fixed `aisync push` and `aisync sync` killing themselves with `SIGSYS` on Android (Termux) when encrypting a plaintext copy that matches `.aisyncencrypt`: the ciphertext's permission bits were set with `os.Root.Chmod`, which calls `fchmodat2`, a syscall Android's seccomp policy forbids, and are now set through the open file
- fixed the pull offering to delete a project whose bundle it could not read, or that arrived under another name after a re-key, as if another device had removed it

### Security

- fixed the push's secret scanner missing post-quantum age private keys (`AGE-SECRET-KEY-PQ-1...`), whose hyphen fell outside its pattern, so such a key could be pushed in plaintext

## [2.1.4] - 2026-12-09

### Changed

- changed the Go modules `filippo.io/age` from `v1.3.2` to `v1.4.0`, `github.com/go-git/go-git/v5` from `v5.19.3` to `v5.19.4` and `github.com/pjbgf/sha1cd` from `v0.7.0` to `v0.8.0`
- changed the Go modules `github.com/charmbracelet/ultraviolet` from `v0.0.0-20261125122737-8ed499892fb4` to `v0.0.0-20261204153200-39a299002c94` and `golang.org/x/crypto` from `v0.59.0` to `v0.60.0`
- refreshed `.github/copilot-instructions.md`, `.github/skills/code-review/SKILL.md` and `CONTRIBUTING.md` to note that the `lint`, `test` and `sast` targets need the pipelines checkout, drop review rules for languages and databases this Go-only repository does not use, and describe `test/` as holding only test doubles
- updated the shared ignore rules of `rios0rios0/pipelines` in `.gitignore`

### Fixed

- fixed the `golangci-lint` failure caused by `filippo.io/age` `v1.4.0` deprecating X25519 keys: aisync keeps X25519 on purpose and says why in the code, because `age` refuses to encrypt to a mix of post-quantum and classic recipients, so a device with a post-quantum key would lock every existing device out of the encrypted files

## [2.1.3] - 2026-12-02

### Changed

- changed the Go modules `charm.land/bubbletea/v2` from `v2.1.2` to `v2.2.0`, `github.com/charmbracelet/ultraviolet` from `v0.0.0-20261119151026-8ecbcf0e188c` to `v0.0.0-20261125122737-8ed499892fb4` and `github.com/charmbracelet/x/ansi` from `v0.11.10` to `v0.12.0`

## [2.1.2] - 2026-11-25

### Changed

- changed the Go module `github.com/charmbracelet/ultraviolet` from `v0.0.0-20261023060817-a45b7c86333f` to `v0.0.0-20261119151026-8ecbcf0e188c`
- changed the Go modules `charm.land/bubbles/v2` from `v2.2.1` to `v2.2.2` and `github.com/rivo/uniseg` from `v0.4.7` to `v0.4.8-0.20261110175422-3a370411ca06`
- changed the Go modules `charm.land/bubbletea/v2` from `v2.1.1` to `v2.1.2`, `github.com/charmbracelet/x/ansi` from `v0.11.9` to `v0.11.10`, `github.com/rios0rios0/cliforge` from `v0.5.3` to `v0.5.4` and `golang.org/x/net` from `v0.62.0` to `v0.63.0`

## [2.1.1] - 2026-11-18

### Changed

- changed the Go modules `github.com/rios0rios0/cliforge` from `v0.5.2` to `v0.5.3` and `github.com/sergi/go-diff` from `v1.4.0` to `v1.4.5`

## [2.1.0] - 2026-11-16

### Added

- added sideways scrolling to the diff pager: the left and right arrows (or `h` and `l`) move across lines wider than the terminal

### Changed

- changed the Go module `github.com/xo/terminfo` from `v1.3.0` to `v1.3.1`
- changed the Go module `golang.org/x/crypto` from `v0.58.0` to `v0.59.0`
- changed the Go modules `charm.land/lipgloss/v2` from `v2.0.6` to `v2.1.1`, `golang.org/x/sync` from `v0.24.0` to `v0.25.0`, `golang.org/x/sys` from `v0.49.0` to `v0.50.0`, `golang.org/x/term` from `v0.47.0` to `v0.48.0` and `golang.org/x/text` from `v0.43.0` to `v0.44.0`
- changed the Go modules `github.com/charmbracelet/ultraviolet` from `v0.0.0-20261008173134-6b8d4baf91b4` to `v0.0.0-20261023060817-a45b7c86333f` and `github.com/spf13/pflag` from `v1.0.10` to `v1.1.0`
- changed the Go version from `1.27.3` to `1.27.4`
- changed the imports and the module requirement of `github.com/charmbracelet/huh` to `charm.land/huh/v2`
- changed the imports and the module requirement of `github.com/charmbracelet/lipgloss` to `charm.land/lipgloss/v2`
- changed the imports and the module requirements of `github.com/charmbracelet/bubbletea` and `github.com/charmbracelet/bubbles` to `charm.land/bubbletea/v2` and `charm.land/bubbles/v2`, and moved the diff pager to their v2 APIs

## [2.0.1] - 2026-11-04

### Changed

- changed the Go module `github.com/xo/terminfo` from `v1.2.0` to `v1.3.0`
- changed the Go module `go.yaml.in/yaml/v3` from `v3.0.5` to `v3.0.6`

## [2.0.0] - 2026-10-29

### Added

- added per-device exclusions: `<tool>/<path>` lines in `~/.config/aisync/exclude` (or the file `AISYNC_EXCLUDE_FILE` names), kept outside the sync repo, opt a path out of pull, push, sync, conversations, `diff` and `status` on that device alone, so a phone can keep its own `settings.json` while every other device goes on sharing it

### Changed

- changed the Go module `github.com/rios0rios0/cliforge` from `v0.5.1` to `v0.5.2`
- changed the Go module `golang.org/x/net` from `v0.61.0` to `v0.62.0`
- moved the agent instructions from `CLAUDE.md` to `AGENTS.md`, keeping a `CLAUDE.md` that imports it
- refreshed `AGENTS.md`, `.github/copilot-instructions.md`, and the code-review skill to point at `AGENTS.md` instead of `CLAUDE.md`, corrected stale dry-run, conflict-prompt, and command-naming references, and trimmed `AGENTS.md` under 200 lines

### Fixed

- fixed `aisync push` and `aisync sync` logging "pushed to remote" when the remote already had every commit, so a run that published nothing read as the one that pushed; they now say there was nothing to push
- fixed `aisync status` counting every encrypted personal file, and every file `.aisyncignore` excludes, as not yet pushed forever: it now counts the three-way plan `aisync sync` executes, so it reports nothing after a sync, counts local deletions, and lists changes waiting in the sync repo and conflicts separately
- fixed the `golangci-lint` `exhaustive` and `gocognit` findings that broke CI after the shared pipelines upgraded the linter: dropped the trailing text the newer `exhaustive` linter rejects (`args not allowed`) from the `//exhaustive:ignore` directives on the sync handler maps, keeping each reason as a plain comment, and extracted `applyOneBundle` from `applyToolBundles` to bring its cognitive complexity back under the `gocognit` limit

### Removed

- **BREAKING CHANGE:** removed `CLAUDE.md` and `AGENTS.md` from the files synced by default (Claude Code's `CLAUDE.md` and `AGENTS.md`, Codex's `AGENTS.md`), together with the `SectionMerger` that joined the copies external sources and `personal/<tool>/` held: these home-level instruction files belong to the dotfiles manager, which renders one for each machine, and a synced copy overwrote, brought back or duplicated it. Copies synced by an earlier version stay where they are, on each device and in the repo, where `aisync push` lists them with the `git rm` command that removes them, and `tools.<name>.extra_allowlist` brings a file back, copied whole

## [1.6.0] - 2026-10-21

### Added

- added a three-way merge for personal files: a change on one device is applied on the others, a deletion propagates when the other copy is unchanged, and a file changed on two devices opens a conflict review that shows when and where each side last changed and a colored diff before you keep this machine's version, take the repo's, skip, apply the answer to all, or quit without writing anything
- added Codex skills, custom agents, prompts, hooks, and `AGENTS.md` to the files synced by default
- added conversation sync: a tool's `transcripts` block in `config.yaml` (`dir`, `logs`, `files`, `max_age`) syncs recent conversations and project memories through a branch that only ever holds the current snapshot, so the repository stays the size of the conversations in the window instead of growing with every session
- added encrypted, HMAC-named storage for conversations that uploads only the conversations that changed, merges again instead of overwriting when another device published first, and keeps each pulled conversation's original modification time
- added log-aware merging for conversations: a conversation continued on one device fast-forwards on the others, one untouched everywhere for longer than `max_age` leaves the snapshot, and project memories changed on two devices go through the conflict review
- added the `--prefer` flag (`local`, `remote`, or `newer`) to `sync`, `push`, and `pull` to resolve personal-file conflicts without prompting; without a terminal, unresolved conflicts are skipped and never overwritten
- added the `sync.use_system_git` option to `config.yaml` to make `--use-system-git` the default for a repo, for SSH keys that live in an agent such as 1Password
- added unified diffs to `aisync diff` for every personal file that differs from the sync repo, with when each side last changed, like `chezmoi diff`

### Changed

- changed `sync` to reconcile personal files once, in both directions, instead of forcing its pull phase to overwrite local edits with the repo copy, and changed `push` to update the sync repo from its remote first, so changes from other devices surface as conflicts instead of being overwritten
- changed personal-file scanning to read through the tool directory as an `os.Root`, so a symlink is followed only when it is relative and stays inside the tool directory and can no longer publish a file from elsewhere on the disk
- changed the Go modules `github.com/Microsoft/go-winio` from `v0.6.3` to `v0.6.4` and `github.com/rios0rios0/cliforge` from `v0.5.0` to `v0.5.1`
- changed the Go version from `1.27.2` to `1.27.3`
- changed the secret and NDA scanners to inspect every uncommitted plaintext file a commit would publish, instead of rescanning the whole `personal/` tree on every push, so a finding in an already-committed file no longer blocks unrelated pushes

### Fixed

- fixed an interrupted `make sast` run leaving the `.codeql-db/` CodeQL database untracked in the repo root, where it could be committed by accident; it is now ignored
- fixed answers piped to the conflict prompt without a terminal being lost after the first conflict: every prompt now reads from one shared input instead of its own read-ahead buffer
- fixed Claude Code's account-synced skill cache (`skills/synced/`), trashed skills, Codex's bundled system skills, and `.gitkeep` placeholders being synced as personal files
- fixed conflict handling on pull: choosing to keep the local copy (or to skip) still overwrote it with the repo copy, and every remote change was reported as a conflict because the manifest and the conflict detector compared checksums in different formats
- fixed encrypted personal files being re-uploaded on every push even when their content had not changed, and pulled scripts and hooks losing their executable bit; a change of the executable bit alone now syncs like a content change
- fixed failed pushes being reported as successful; the command now exits with an error and the next push retries the commit it kept
- Fixed linter issues in sync reliability PR: resolved variable shadowing in pull.go, reduced nested complexity in status.go, and fixed gosec/noctx warnings for SSH agent connection
- fixed personal files already committed as plaintext staying readable after a matching `.aisyncencrypt` pattern was added: a push or sync now encrypts them in place, including those of tools not installed on the device, in a commit of its own that conflict reviews skip so each file keeps the date of its last real change, and `--dry-run` lists them
- fixed pulled memory files losing their CRLF line endings: conversations and memory files are now written byte for byte, like personal files
- fixed pulled personal files losing their CRLF line endings, which made the receiving device push each such file back as its own change; personal files are now written byte for byte
- fixed the CI lint stage, which now fails on findings: every unit test runs in parallel as `paralleltest` and `tparallel` require, tests that set environment variables stay sequential in their own functions, and git-backed tests no longer depend on the developer's commit signing or global hooks, which made them fail intermittently
- fixed the secret scanner flagging connection strings made only of variable references, such as `"${DATABASE_HOST}:${DATABASE_PORT}"`

### Removed

- removed the conflict detector and the `.conflict.<device>` files it wrote next to local files, replaced by the three-way merge

## [1.5.13] - 2026-10-14

### Changed

- changed the Go modules `github.com/charmbracelet/x/ansi` from `v0.11.8` to `v0.11.9`, `github.com/Microsoft/go-winio` from `v0.6.2` to `v0.6.3` and `golang.org/x/net` from `v0.59.0` to `v0.61.0`
- changed the Go modules `github.com/mattn/go-runewidth` from `v0.0.30` to `v0.0.31` and `github.com/rios0rios0/cliforge` from `v0.4.7` to `v0.5.0`
- changed the Go modules `golang.org/x/crypto` from `v0.57.0` to `v0.58.0`, `golang.org/x/sys` from `v0.48.0` to `v0.49.0`, `golang.org/x/term` from `v0.46.0` to `v0.47.0` and `golang.org/x/text` from `v0.42.0` to `v0.43.0`
- changed the Go version from `1.27.1` to `1.27.2`

## [1.5.12] - 2026-10-07

### Changed

- changed `install.sh` to stop using `local`, which POSIX `sh` does not define, so the script runs under any POSIX shell and passes ShellCheck
- changed the Go module dependencies to their latest versions
- changed the unit tests to build without the `unit` tag, so a plain `go test ./...`, the IDE and the linter all see them, and fixed what the linter then found in them: error assertions that kept going after a failure, subtests that ran one by one inside parallel tests, and unused parameters in the test doubles

### Fixed

- fixed `install.sh` ending in a 404 on 32-bit x86 and ARM machines, for a release asset that is never built: it now stops with a message that releases are published for amd64 and arm64 only
- fixed `install.sh` failing with a 404 for every pinned version: it prefixed the version given with `--version` or `AISYNC_VERSION` with a `v` that the release tags do not carry, so it now accepts `1.0.0` and `v1.0.0` alike
- fixed `install.sh` installing the Windows binary without its `.exe` extension, which left it unrunnable from PowerShell and cmd: it now installs `aisync.exe` and checks for `unzip` before downloading
- fixed shell completion checking for a newer release: `completion`, which a shell runs from its startup file, and the `__complete` requests behind every TAB press each started a lookup that never answered before they exited, spending the day's update check where nobody could see it

## [1.5.11] - 2026-09-30

### Changed

- changed the Go module dependencies to their latest versions

## [1.5.10] - 2026-09-14

### Changed

- changed the Go module dependencies to their latest versions

## [1.5.9] - 2026-09-10

### Changed

- changed the Go module dependencies to their latest versions

## [1.5.8] - 2026-09-09

### Changed

- changed the Go module dependencies to their latest versions

## [1.5.7] - 2026-09-08

### Changed

- changed both `chlog new` examples in the AI-assistant instruction block of `CLAUDE.md` and `.github/copilot-instructions.md` to `--body '<past-tense description>'`: changelog bodies here are written in simple past tense, and the body is single-quoted because it carries backticks that a double-quoted shell argument would command-substitute, and added the line telling the reader to write an apostrophe inside the single-quoted body as `'\''`, since bodies here carry possessives, and switched the 3 other hand-written `chlog new` examples in `.github/copilot-instructions.md`, `CONTRIBUTING.md`, and `.github/skills/code-review/SKILL.md` to the same single-quoted body argument

## [1.5.6] - 2026-09-04

### Changed

- changed the Go module dependencies to their latest versions

## [1.5.5] - 2026-09-03

### Changed

- changed the Go module dependencies to their latest versions

## [1.5.4] - 2026-09-02

### Changed

- changed the Go version to `1.27.1` and updated all module dependencies

## [1.5.3] - 2026-09-01

### Changed

- changed the Go module dependencies to their latest versions

## [1.5.2] - 2026-08-29

### Changed

- changed the Go module dependencies to their latest versions

## [1.5.1] - 2026-08-28

### Changed

- changed the Claude workflows to call the reusable workflows in `rios0rios0/pipelines` instead of `rios0rios0/.github`, which is where every other reusable workflow and composite action already live, and renamed them to `claude-review.yaml` and `claude-mention.yaml`, matching the `reusable-claude-review.yaml` / `reusable-claude-mention.yaml` definitions they call
- changed the Go module dependencies to their latest versions

### Fixed

- restored the `.changes/unreleased/` directory with a `.gitkeep`, so the release tooling keeps recognising this project as [chlog](https://github.com/luizjhonata/chlog)-based after a release consumes the last fragment. Git tracks files rather than directories, so the bump commit that removed the final fragment removed the directory too, and the next run read the empty `[Unreleased]` section as "nothing to release"
- restored the `id-token: write` permission on both Claude workflow callers. Without it the caller grants less than the reusable workflow declares, which GitHub rejects before the job starts -- runs ended in `startup_failure`. The action needs the scope because `setupGitHubToken()` exchanges a GitHub OIDC token for the GitHub App token it posts with, unless a `github_token` is passed explicitly.

### Removed

- removed the unused `id-token: write` permission from the Claude workflow callers, and changed `claude-review.yaml`'s display name to `Claude Review` so it matches its file name and its `Claude Mention` sibling. `anthropics/claude-code-action` needs `id-token: write` only for workload identity federation or the Bedrock / Vertex / Foundry OIDC paths; these authenticate with `claude_code_oauth_token`, so the scope allowed minting OIDC tokens for any audience without ever being used.

## [1.5.0] - 2026-08-26

### Added

- added a tailored `code-review` skill under `.github/skills/` so GitHub Copilot reviews changes against the [rios0rios0/guide](https://github.com/rios0rios0/guide/wiki) standards and this repository's own load-bearing invariants

### Changed

- changed the changelog to [chlog](https://github.com/luizjhonata/chlog) fragments: a change now writes its own YAML file under `.changes/unreleased/` through `chlog new --kind <Kind> --body "..."`, and `CHANGELOG.md` is GENERATED from them at release time by `chlog batch auto && chlog merge`. That is the one thing a single shared file cannot do — two branches each adding an entry no longer touch the same lines, so a rebase that used to conflict on `CHANGELOG.md` now conflicts on nothing. The `[Unreleased]` section was empty, so nothing had to be carried across. AutoBump already reads the fragments directly, so the release flow is unchanged.
- changed the Go module dependencies to their latest versions

### Fixed

- fixed the `main` pipeline, which every repository's `sast:gitleaks` job had been failing since the code-review skill landed: the skill's own security bullet listed credential prefixes verbatim to warn against writing them, and the scanner's second pass matches those prefixes on their own, so the warning tripped the rule it was describing. The bullet now names the vendors instead, and the commit that carried the original wording is allowlisted by fingerprint in `.gitleaksignore`, because the scan walks the whole history reachable from `HEAD` and no edit at the tip can clear a past commit. No credential was ever committed.
- fixed the Go prerequisite in `CONTRIBUTING.md`, which asked for 1.26+ while `go.mod` requires 1.27.0

## [1.4.27] - 2026-08-25

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.26] - 2026-08-24

### Changed

- changed struct literals and `errors.As` calls to the Go 1.27 forms required by the `modernize` linter
- changed the Go module dependencies to their latest versions
- changed the Go version to `1.27.0` and updated all module dependencies
- refreshed `CLAUDE.md` and `.github/copilot-instructions.md` to document age identity provisioning via the `aisync key import-from-op` command and the `encryption.op` 1Password config

### Fixed

- fixed `make test` and `make sast` leaving generated reports (`reports/`, `coverage.txt`, `coverage.xml`, `cobertura.xml`, `junit.xml`) as untracked files by adding them to `.gitignore`

## [1.4.25] - 2026-08-17

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.24] - 2026-08-16

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.23] - 2026-08-15

### Changed

- changed the Go version to `1.26.6` and updated all module dependencies

## [1.4.22] - 2026-08-13

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.21] - 2026-08-12

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.20] - 2026-08-11

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.19] - 2026-08-07

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.18] - 2026-08-04

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.17] - 2026-07-30

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.16] - 2026-07-27

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.15] - 2026-07-16

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.14] - 2026-07-14

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.13] - 2026-07-13

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.12] - 2026-07-10

### Changed

- changed the Go module dependencies to their latest versions
- changed the Go version to `1.26.5` and updated all module dependencies

## [1.4.11] - 2026-07-03

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.10] - 2026-07-02

### Changed

- changed the Go module dependencies to their latest versions

### Security

- replaced `secrets: inherit` with an explicit `CLAUDE_CODE_OAUTH_TOKEN` pass-through in the Claude Code workflows to satisfy the `secrets-inherit` least-privilege check

## [1.4.9] - 2026-06-24

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.8] - 2026-06-22

### Fixed

- fixed `aisync self-update --dry-run` failing with "unknown flag: --dry-run": the `self-update` command read the `--dry-run` flag but never registered it, so the flag was rejected

## [1.4.7] - 2026-06-18

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.6] - 2026-06-09

### Changed

- changed the Go module dependencies to their latest versions
- refreshed `.github/copilot-instructions.md` to correct the atomic apply file reference from `atomic_apply.go` to `atomic_apply_service.go`

## [1.4.5] - 2026-06-03

### Changed

- changed the Go module dependencies to their latest versions
- changed the Go version to `1.26.4` and updated all module dependencies

## [1.4.4] - 2026-05-25

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.3] - 2026-05-22

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.2] - 2026-05-20

### Changed

- changed the Go module dependencies to their latest versions

## [1.4.1] - 2026-05-19

### Changed

- changed the Go module dependencies to their latest versions
- refreshed `.github/copilot-instructions.md` to correct the bundle filename derivation from `sha256` to `hmac_sha256` (changed in 1.2.0)

## [1.4.0] - 2026-05-08

### Added

- added `SSHAliasRepository` domain interface and `SSHConfigAliasRepository` infrastructure implementation for parsing `~/.ssh/config`
- added automatic 1Password age identity import during `aisync init` clone when `encryption.op.enabled = true` in the cloned `config.yaml`
- added SSH alias fallback in `aisync init` clone: tries the bare hostname first, then retries with each matching `Host` alias from `~/.ssh/config` (e.g. `github.com-mine`)

### Changed

- changed `extractSSHHostname` and `rewriteSSHHost` to handle any `<user>@<host>:<path>` scp-style URL, not only the `git@` prefix
- changed `SSHAliasRepository.ResolveAliases` to return `([]string, error)` so I/O and scan failures surface as warnings instead of being silently swallowed
- changed the Go version to `1.26.3` and updated all module dependencies
- extracted repeated string literals (`"shared"`, `"personal"`, allowlist patterns, forge hostnames, `cmdUseList`) into named constants to satisfy `goconst`
- refactored `PullCommand.Execute` into smaller helpers (`applyHooksExclude`, `fetchAndVerifySources`, `applyToolDirectories`, `finalizeState`) so cognitive complexity stays under the linter threshold

### Fixed

- fixed `aisync init` clone so 1Password auto-import skips when an age identity already exists at the configured path, preventing accidental key overwrites
- fixed `aisync pull` returning early when `sources` is empty, which prevented personal files from ever being applied to AI tool directories
- fixed `importFromOpIfConfigured` swallowing real config-load failures: it now propagates errors other than `os.ErrNotExist` instead of silently no-oping
- fixed SSH alias retry so the partial `.git/` skeleton left by a failed `go-git` clone is removed between attempts, preventing the alias fallback from always failing with `destination path already exists`
- fixed unused `//nolint:gosec` directives in `internal/infrastructure/ui/diff_viewer.go` and `internal/infrastructure/ui/prompt.go`

## [1.3.1] - 2026-05-01

### Changed

- changed the Go module dependencies to their latest versions

## [1.3.0] - 2026-04-30

### Added

- added `aisync key import-from-op` to import an age identity from a 1Password item via the official `op` CLI. Activated by adding an `encryption.op` block to `config.yaml` (`enabled`, `vault`, optional `item` defaulting to `aisync.age`); the command reads the `private key` field of the named item and writes it to the same identity path every other key operation uses (`encryption.identity` → `AISYNC_KEY_FILE` → `~/.config/aisync/key.txt`), then appends the derived public key to `recipients`, which let new devices restore the existing aifiles age identity without copying the private key file between machines manually
- added `EncryptionService.ImportKeyContent` for write-from-memory imports so secret material fetched from `op` (and future non-file sources) never lands in a temp file on disk

### Changed

- changed the Go module dependencies to their latest versions

## [1.2.1] - 2026-04-29

### Changed

- changed the Go module dependencies to their latest versions

## [1.2.0] - 2026-04-28

### Added

- added `aisync init --refresh-scaffolding` for upgrading older aifiles repos whose scaffolding pre-dates recent template changes. The flag overwrites `.gitignore`, `.aisyncignore`, and `.aisyncencrypt` with the latest default templates while leaving `config.yaml`, repo content, and Git state untouched. Without this flag, users who initialised their repo before the comprehensive `.aisyncencrypt` pattern list landed had no in-tool way to pick up new defaults like `personal/**/mcp.json` or `personal/**/*.key`, leaving credentials in plaintext on every push

### Changed

- changed `YAMLConfigRepository.Save` to emit string values in single-quoted style (`branch: 'main'`) while keeping booleans, integers, floats, and map keys unquoted. Aligns the file `aisync` writes during `init`, `source add`, `nda add`, `key add-recipient`, and other config-mutating commands with the project's YAML convention. Round-trips with `Load` are preserved verbatim — no observed values change

### Fixed

- fixed `aisync init` shipping an `.aisyncignore` template that did not exclude tool-managed `.gitignore` files. When `personal/cursor/.gitignore` (synced verbatim from `~/.cursor/.gitignore`, which begins with `*` to ignore everything in the tool dir) landed in a freshly-initialised aifiles repo, it silently caused git to ignore freshly-encrypted `personal/cursor/mcp.json.age` and any sibling `.age` file inside the same directory — `aisync push` would report "1 file collected" while the encrypted ciphertext never made it into the commit. The default `.aisyncignore` now contains `**/.gitignore`, forcing the repo root `.gitignore` to be the single source of truth for git-ignore semantics inside aifiles

### Security

- changed bundle ciphertext to be padded up to a fixed size bucket before age encryption. Each gzipped tarball is padded with cryptographic-random bytes (appended after the gzip end marker; gzip reader uses `Multistream(false)` on extract so the trailing bytes are ignored) up to the smallest entry in `bundleSizeBuckets` that fits — powers of 2 from 16 KiB to 128 MiB. Without this, an attacker reading bundle file sizes in the public-clone view could profile activity per project (a 9 MiB bundle is more interesting than an 88 KiB one) without decrypting anything; with this, two bundles in the same bucket are byte-length-indistinguishable. Smallest realistic project (88 KiB before padding) now lands at 128 KiB on disk; the largest tested case (9.3 MiB) lands at 16 MiB. Storage overhead per bundle averages ~25% (between an actual size and the next power of 2). Padding bytes are random rather than deterministic so two pushes of identical content still produce distinct ciphertext bytes — closing an equality-comparison oracle that would otherwise let an attacker correlate pushes across devices
- changed the bundle filename derivation from `sha256(directory_name)[:16]` to `HMAC-SHA256(per-repo-key, directory_name)[:16]`, where the per-repo key is HKDF-derived from the device's age identity at `config.Encryption.Identity` (info string `aisync-bundle-name-v1`). The old scheme was a confirmation oracle: an attacker who guessed a project directory name (e.g. `~/Development/dev.azure.com/<company>/<project>`) could compute the hash and verify against `personal/<tool>/<bundle>/*.age` filenames in the public-clone view, even though they could not decrypt the bundle contents. With HMAC, the attacker needs the age private key to compute or verify any bundle name — the same key required to decrypt the bundle, so the oracle is closed. **BREAKING CHANGE:** the `BundleService.HashName` interface signature changed from `HashName(name string) string` to `HashName(name, identityPath string) (string, error)`. Existing aifiles repos initialised under the SHA-256 scheme will produce orphaned `.age` files on the next push (their filenames won't match the HMAC names the new push generates). Either run `aisync bundles prune` after the next push to remove orphans, or wipe-and-recreate the repo to start clean. A future migration command will rename old bundles in place; until then, manual cleanup is required

## [1.1.1] - 2026-04-28

### Changed

- changed the Go module dependencies to their latest versions
- refreshed `CLAUDE.md` and `.github/copilot-instructions.md` to document the bundle sync architecture added in 1.1.0 and fix the `RegexSecretScanner` source filename reference (`secret_scanner.go`, not `regex_secret_scanner.go`)

### Fixed

- fixed `aisync init` not creating a `.gitignore` in the aifiles repo, which left `.aisync/state.json` (per-device ETag cache) and `.aisync/journal.json` (per-pull atomic-apply state) showing as untracked on every device. The default `.gitignore` excludes `.aisync/*` while preserving `.aisync/.gitkeep` so the directory itself stays tracked. Both the `executeCreate` and `executeClone` paths now backfill the file when missing

## [1.1.0] - 2026-04-25

### Added

- added `~/.claude/scripts/**` to the compiled-in claude allowlist so personal helper scripts referenced from `hooks.json` can sync alongside their callers without per-user `extra_allowlist` configuration.
- added `~/.cursor/mcp.json` to the compiled-in cursor allowlist, paired with a default `personal/**/mcp.json` entry in the `aisync init` `.aisyncencrypt` template so MCP server configs (which often carry API tokens or workspace-leaking paths) sync as age ciphertext on every fresh device.
- added bundle-aware push and pull pipelines. `aisync push` walks every configured `BundleSpec`, produces one bundle per source subdirectory, and writes the ciphertext under `personal/<tool>/<target>/`. The dry-run summary counts bundles toward both the file total and the encrypted total. `aisync pull` decrypts every bundle that arrived from the remote and merges its files into the matching local source directory using a configurable merge strategy.
- added cross-device deletion detection backed by a per-device cache at `~/.cache/aisync/bundle-state.json` (mode `0600`, never committed). Pulls compute `removed = (cached hashes) - (remote hashes)` and prompt the user before removing each local source directory whose bundle disappeared upstream. Auto-removal is intentionally avoided so a transient `rm -rf` on one machine cannot turn into a remote nuke.
- added per-tool project-bundle sync. Each `tools.<name>.bundles[]` entry in `config.yaml` declares a tool-relative source directory whose immediate subdirectories are each packaged into one age-encrypted gzip-compressed tarball under `personal/<tool>/<target>/<sha256(name)[:16]>.age`. The bundle filename is intentionally a hash so directory names that may contain project paths or company codenames never appear in the git tree. The internal `_aisync-manifest.json` carries the original directory name so pull-side code can restore it locally.
- added the `aisync bundles prune` subcommand: walks every configured bundle target, asks the user about each `.age` file whose source directory no longer exists locally, and deletes the confirmed orphans from the sync repo (the deletion is committed by the next push).
- added the `BundleModeWhole` bundle mode (`tools.<name>.bundles[].mode: whole`) for source directories that contain loose files instead of subdirectories (e.g. `~/.claude/plans/`, `~/.claude/todos/`). In whole mode the entire source is packaged as one age-encrypted tarball, complementing the existing default `subdirs` mode that produces one bundle per immediate subdirectory.
- added the `mtime` and `replace` bundle merge strategies. `mtime` (default) keeps whichever copy of a file has the newer modification time, preserves files that exist only locally, and adds files that exist only in the bundle — the right semantics for memory-style append-mostly content where two devices may both append independently. `replace` overwrites local content unconditionally for users who want bundle-first semantics.

### Fixed

- fixed `ParseEncryptPatterns` to extract the first whitespace-separated token from each line, so `.gitattributes`-style rows like `personal/*/settings.local.json    encrypt` resolve to the path glob instead of being stored as a literal that never matches. Before this fix, a `.aisyncencrypt` shipped with the action keyword silently produced zero encrypted files on push.

## [1.0.3] - 2026-04-24

### Changed

- changed the Go module dependencies to their latest versions

## [1.0.2] - 2026-04-17

### Changed

- changed the Go module dependencies to their latest versions

## [1.0.1] - 2026-04-16

### Changed

- changed the Go module dependencies to their latest versions

## [1.0.0] - 2026-04-15

### Added

- added `.github/copilot-instructions.md` with architecture, testing, security, and anti-pattern guidance so GitHub Copilot and other AI assistants produce code matching the project's Clean Architecture layout, BDD test discipline, and encrypt/scan gates
- added `aisync push --skip-nda-scan` and `--dry-run` flags (the existing `--skip-secret-scan` is unchanged) so emergency bypasses and preview runs are explicit and visible
- added `nda.auto_derive`, `nda.heuristics`, `nda.auto_derive_exclude`, and `nda.dev_roots` keys to `config.yaml` for users who need to tune the auto-derivation pipeline (defaults: auto_derive on, heuristics on, exclude empty, dev_roots empty so the built-in defaults apply)
- added `Tool.ExtraAllowlist` (`tools.<name>.extra_allowlist` in `config.yaml`) — a per-tool user-extensible list of gitwildmatch patterns that complements the compiled-in allowlist. Lets users opt in to syncing additional paths for a given tool (e.g. `my-research/**`) without patching aisync source code
- added a fourth content-aware protection layer to `aisync push`: the **NDA scanner** runs on every unencrypted file alongside the credential regex scanner and blocks the push if any file contains a forbidden term. Three sources feed the scanner simultaneously: an explicit user-managed list stored encrypted in the sync repo, terms auto-derived from machine state (git remotes, gitconfig user.email, ssh-config host aliases, dev-directory layouts), and a small set of compile-time heuristic shape checks (hardcoded home paths, WSL OneDrive paths, ADO/GitHub org URLs, ssh-host alias patterns). The whole stack exists so the user never has to manually grep `~/.claude/rules/**` for company names, project codenames, or customer-environment paths before pushing
- added auto-derivation from machine state: every push (unless `nda.auto_derive: false` is set in `config.yaml`) extracts forbidden-term candidates from `git config --global user.email` (skipping a public-free-mail allowlist of gmail/outlook/icloud/etc.), `git remote get-url origin` for every repo found under `~/Development`, `~/workspace`, `~/code`, `~/src`, `~/projects`, and `~/go/src` to depth 4, the `~/Development/dev.azure.com/<org>/<project>/` directory layout (and equivalent `github.com`/`gitlab.com`/`bitbucket.org` two-level walks), and `~/.ssh/config` `Host <forge>-<alias>` entries. The user's own GitHub login (from `gh api user`) is filtered out so personal repos are not flagged. Results are cached at `~/.cache/aisync/derived-terms.txt` (`0600`, never committed) for one hour to keep push latency negligible
- added automatic recipient registration in `aisync init` create mode when an age identity already exists at the configured path: the public key is derived via `ExportPublicKey` and added to `config.Encryption.Recipients` so fresh configs on machines with a pre-existing key immediately encrypt as expected (previously the fresh config silently shipped `recipients: []` and push would write plaintext)
- added default `.aisyncignore` and `.aisyncencrypt` scaffolding to `aisync init` — fresh repos start with safe basename-ignore patterns and a broad default encrypt pattern set covering memories, local settings, private keys (`*.key`, `*.pem`, `*.p12`, `*.pfx`, `*.jks`, `id_rsa`, `id_ed25519`, GPG keyrings), credential files (`.netrc`, `.pypirc`, `.npmrc`, `.dockerconfigjson`, `credentials*`, `auth.json`, `*.token`, `*.credentials`), env files, and session/cookie state
- added legacy-repo upgrade path in `aisync init` clone mode: missing `.aisyncignore`/`.aisyncencrypt` files are backfilled with defaults while existing user-customized content is left untouched
- added loud legacy-file warning on `aisync push` (and `--dry-run`): any file already in `personal/<tool>/` whose tool-relative path is no longer allowlisted triggers a `WARN` listing each obsolete path plus the exact `git -C <repo> rm -r ...` command to remove them. Non-destructive — push never deletes, it only reports — so users upgrading from the deny-list era are guided to clean up leftover `projects/**`, `paste-cache/**`, etc. on their own schedule
- added the `aisync nda` command group: `add`, `remove`, `list [--show]`, and `ignore`. The explicit forbidden list lives encrypted at `<repo>/.aisync-forbidden.age` (age-encrypted to the same recipients as the rest of the sync repo), so it travels between devices via the normal git flow with no extra cross-device handoff beyond the existing age key. Default matching is canonical-form substring (lowercase + NFKD-stripped + alphanumeric-only), so a single entry like `ContosoSecurity` automatically catches `Contoso Security`, `contoso-security`, `CONTOSO_SECURITY`, `Contoso.Security`, and `contosó-sécurity` without the user enumerating variants. The `--word` flag adds word-boundary enforcement for short or generic terms; the `--regex` flag accepts a raw Go regex for power users

### Changed

- **BREAKING CHANGE:** replaced the compiled-in deny-list with a per-tool allowlist. aisync no longer tries to enumerate every new runtime/cache/transcript directory each AI vendor adds; instead, each known tool (`claude`, `cursor`, `copilot`, `codex`) has a small explicit list of syncable paths (`rules/**`, `agents/**`, `commands/**`, `hooks/**`, `hooks.json`, `skills/**`, `memories/**`, `output-styles/**`, `settings.json`, `settings.local.json`, `CLAUDE.md`, `AGENTS.md`, and per-tool equivalents) and everything else is NOT synced. Tools that lack a compiled-in entry fall back to a conservative default allowlist covering common cross-vendor conventions (`rules/**`, `agents/**`, `commands/**`, `skills/**`, `instructions/**`, `memories/**`, `settings*.json`). Users who were syncing paths outside this list (plugins, plans, custom subdirs) must add them to `tools.<name>.extra_allowlist` in `config.yaml`. The allowlist uses a strict matcher that does NOT fall back to basename matching, so a pattern like `CLAUDE.md` matches only the file at the tool root, not any file named `CLAUDE.md` deeper in the tree
- changed `aisync init` create mode to include **only detected (installed) tools** in the fresh `config.yaml`; tools that are not present on the device are omitted entirely rather than shipped as `enabled: false` placeholders. To enable additional tools later, add them to `config.yaml` by hand or re-run `aisync init` on a machine where they are installed
- changed the Go version to `1.26.2` and updated all module dependencies
- extended the `.aisyncignore` and `.aisyncencrypt` matcher to understand trailing-slash directory patterns (e.g. `plans/`) using the same contiguous-segment semantics as the compiled deny-list, so user ignore/encrypt files can cleanly exclude or mark whole directory trees
- pinned `aisync init` (create mode) to initialize the local Git repository on branch `main` regardless of the system's `init.defaultBranch` setting, so the fresh repo, `sync.branch` in `config.yaml`, and the assumed remote default always agree from the first commit
- refactored `aisync init` (create mode) to save `config.yaml` exactly once, after the age identity and recipient list are populated in memory; eliminates the interrupt window where a partial init could land the repo with `recipients: []` on disk and silently push plaintext secrets on the next `aisync push`
- simplified `aisync init` directory scaffolding to create only `personal/`, `shared/`, and `.aisync/` at the repo root; tool subdirectories (e.g. `personal/claude/rules/`) now emerge organically from `push`/`pull` as tools are detected, so fresh repos are no longer polluted with empty placeholder folders for AI tools the user does not actually use
- tightened the NDA auto-derivation filter so a fresh `aisync push --dry-run` produces meaningful findings instead of 100+ noise hits. `DirectoryLayout` now skips dotfile directories (`.idea`, `.vscode`, `.claude`, `.git`, `.github`, `.devcontainer`) under every forge root since they are universal IDE/tooling markers, never company identifiers. `addDerived` now drops canonical-form matches against a compile-time stop list of generic project-layout names (`backend`, `frontend`, `common`, `shared`, `core`, `src`, `lib`, `libs`, `docs`, `test`, `tests`, `internal`, `public`, `private`, `app`, `apps`, `api`, `apis`, `www`, `web`, `mobile`), URL-path conventions (`v1`, `v2`, `v3`, `v4`), branch names (`main`, `master`, `develop`), and AI-tool markers (`claude`, `cursor`, `vscode`, `idea`). Before this fix, a developer with `~/Development/dev.azure.com/<org>/backend/` on disk would see every English sentence containing the word "backend" in synced rule/command/agent files fire the NDA scanner — 100% false-positive rate, rendering the scanner unusable without aggressive per-device `nda.auto_derive_exclude` tuning. Users who genuinely need any of these as a forbidden term can still add it explicitly via `aisync nda add <term>` — the explicit list is checked independently and wins over the stop list
- upgraded the `.aisyncignore`/`.aisyncencrypt` matcher to support gitwildmatch-style `**` across path separators, so patterns like `personal/**/memories/**` match nested paths (`personal/claude/memories/nested/user.md`) the same way `.gitattributes` does — the tool and the Git clean/smudge filter can no longer disagree on recursive wildcards and silently leak plaintext from deep directory trees

### Fixed

- fixed `.aisyncencrypt` path matching in `push` so patterns like `personal/*/memories/**` and `personal/*/settings.local.json` actually match during dry-run, real push, and secret scan (previously matched against tool-relative paths, causing silently plaintext commits of content that should have been encrypted)
- fixed `MockConfigRepository.Load` to return a zero-value `*entities.Config` when the mock's `Config` field is nil. Purely a test-double convenience (not a mirror of production semantics — the real `YAMLConfigRepository.Load` wraps the underlying `os.ReadFile` error and returns `(nil, wrapped-err)` for missing files). Prevents a latent nil-pointer-deref foot-gun where a future test that forgot to set `Config` would crash the caller with a nil deref instead of getting a clean default config; tests that need to exercise the real missing-file error path should set `LoadErr` explicitly
- fixed a secret-scanner bypass where `scanForSecrets` skipped every file whose path matched an encrypt pattern, even when `config.Encryption.Recipients` was empty and `copyPersonalFile` had therefore written the file as plaintext (reachable via `aisync init` clone without `--key` import, or a stale `recipients: []` config). The scanner now mirrors the recipients gate from `copyPersonalFile`, so pattern-matched plaintext files are still scanned for leaked secrets. `copyPersonalFile` also logs a loud warning when a pattern matches but no recipients are configured, so operators notice the misconfiguration instead of silently committing plaintext
- fixed a slice-aliasing foot-gun in the NDA auto-deriver's `applyExcludes`: the exclude filter previously reused the input slice's backing array via `terms[:0:len(terms)]`, which was safe for current callers but would silently mutate the input for any future caller that kept its own reference to `terms`. Now allocates a fresh slice bounded at `len(terms)` capacity
- tightened NDA auto-derivation test coverage with a cross-source canonical-form dedupe case, a strict boundary-only adversarial case for the `ado-org-url` heuristic (`xhttps://dev.azure.com/CorporateOrg` — the inner pattern is otherwise valid so only the `(?:^|[^A-Za-z0-9.])` anchor can reject it), and end-to-end tests for `ExecGitInspector.EmailDomain` covering the public-free-mail allowlist (gmail/outlook), case-folding, malformed emails, and unset `user.email`

### Security

- closed the content-leak class that path allowlists, `.aisyncencrypt`, and credential regexes all miss by design: plaintext company names, project codenames, customer environment paths, and ADO/GitHub org URLs that legitimately live inside an allowlisted, unencrypted file (a `claude/rules/*.md` rule, an `agents/*.md` agent definition, etc.). The new NDA scanner runs on every push and blocks if any unencrypted file contains a forbidden term from the explicit list, the auto-derived machine-state list, or the compile-time heuristic shape checks. Findings are reported with the source tag (`user`, `auto-derived:<origin>`, `heuristic:<name>`) so the user can see exactly which knob fixes each hit, and the `aisync nda ignore <term>` workflow exists to silence specific false positives without disabling the whole pipeline
- closed the silent-leak class where every new subdirectory a vendor adds under `~/.claude/`, `~/.cursor/`, `~/.codex/`, etc. became syncable by default until someone noticed and filed a deny-list patch. The immediate trigger was `claude/paste-cache/` (a brand-new Claude Code runtime directory that the deny-list had not been updated for), which was about to leak the raw text of every recent paste — including full conversation context — into the public sync repo. With the new per-tool allowlist, unknown content is never synced, period. The failure mode flips from "silent plaintext leak when a vendor ships a new feature" to "loud skip of something unusual"
- pull and diff flows now refuse to apply a file from an external source to a tool directory unless the file's tool-relative path is in that tool's allowlist, logging a warning when a source tries to deliver an out-of-bounds path. A rogue or misconfigured source can no longer drop content into `.claude/projects/`, `.cursor/chats/`, or any other path the allowlist does not cover
- replaced the compiled-in deny-list with per-tool allowlist enforcement so only explicitly approved tool-relative paths are synchronizable by default. Claude/Cursor/Codex conversation transcripts, runtime state, backups, shell snapshots, file snapshots, IDE state files, and other non-allowlisted content such as `.claude/projects/`, `.claude/paste-cache/`, `.claude/history.jsonl`, `.cursor/chats/`, `.cursor/mcp.json`, `.codex/sessions/`, and `.aisync/state.json` are now blocked unless a user explicitly opts in via that tool's `extra_allowlist`
- the watch service now filters fsnotify and polling events through the per-tool allowlist instead of the old deny-list, so auto-push on file change can no longer stream a new runtime directory into the repo before the user notices. `WatchService.Watch` now takes a list of `WatchedTree` structs carrying the tool name and `extra_allowlist` per tree

## [0.1.0] - 2026-04-14

### Added

- added `--from-url` flag on `aisync source add` to import source definitions from YAML URLs
- added `--path` flag on `aisync source add` to restrict mappings to a subdirectory
- added `--polling-interval` flag on `aisync watch` for configuring file change detection interval
- added `--use-system-git` flag for environments where `go-git` has compatibility issues
- added `.gitattributes` creation with LF line ending enforcement and encryption filter patterns
- added `aisync device list/rename/remove` commands for managing registered devices
- added `aisync diff` command with summary/detailed modes, reverse mode, and external tool support
- added `aisync doctor` command with 7 diagnostic checks including Git connectivity
- added `aisync init` command to create or clone an `aifiles` repository
- added `aisync key generate/import/export/add-recipient` commands for `age` encryption management
- added `aisync migrate` command for legacy setup migration
- added `aisync pull` command to fetch from external sources and apply to AI tool directories
- added `aisync push` command with personal file detection, secret scanning, and dry-run mode
- added `aisync source add/remove/list/update/pin` commands to manage external sources
- added `aisync status` command to show sync state, source freshness, and offline indicator
- added `aisync sync` command combining pull and push in a single workflow
- added `aisync version` and `aisync self-update` commands
- added `aisync watch` command with `fsnotify`/polling dual-mode and auto-push debounce
- added `bubbletea` interactive diff viewer with keyboard scrolling
- added `gh repo create` suggestion in `aisync init` create flow
- added automatic version check on CLI startup using `CheckForUpdates()`
- added compiled-in deny-list for credentials, session transcripts, and plugin caches
- added CRLF-to-LF line ending normalization in atomic apply with binary file detection
- added cross-source file conflict detection and warning in `aisync source update`
- added force-push detection with user confirmation prompt
- added git clean/smudge filters for transparent `age` encryption (`_clean`/`_smudge` subcommands)
- added interactive TUI prompts via `charmbracelet/huh` with non-interactive fallback
- added manifest file (`.aisync-manifest.json`) for provenance tracking and deletion detection
- added offline connectivity indicator to `aisync status` output
- added per-file confirmation prompts during pull
- added recency warning when local files differ from incoming changes
- added shared/personal namespace separation with file-level precedence
- added tarball-only external source fetching with HTTP `ETag` and `Last-Modified` caching (zero API calls)
- added Tier 1 AI tool detection (Claude Code, Cursor, GitHub Copilot, Codex, Gemini CLI, Windsurf)
- added tool detection during `aisync init` clone workflow
- added Windows `%APPDATA%` config path resolution and `%ENVVAR%` expansion

### Changed

- changed `aisync diff` dry-run output to use KB/MB formatting and show line count deltas
- changed `aisync init` to parse `config.yaml` for encryption identity in clean/smudge filters

### Fixed

- fixed deny-list patterns: `.claude/.oauth` now uses trailing wildcard `.claude/.oauth*`
- fixed deny-list patterns: `.claude/projects/*/session` now uses trailing wildcard `.claude/projects/*/session*`
- fixed deny-list wildcard matching to support multiple `*` segments in a single pattern
