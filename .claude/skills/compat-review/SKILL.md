---
name: compat-review
description: Review a yq PR or local diff for backward-compatibility risk — changed output, flags, exit codes, operator semantics, encoder/decoder behaviour, weakened test expectations — and check that any deliberate breaking change (e.g. a new security default) has an opt-out and migration path. Use when asked to review a yq PR, branch or diff, or to check whether a change could break existing users' scripts or CI.
---

# yq compatibility review

yq runs unattended in many CI/CD pipelines, so a "more correct" output change
can still break someone's build. This review looks for **behaviour change**,
not just bugs.

## 1. Gather the change

- PR number or URL: `gh pr view <n>` (description, labels) and `gh pr diff <n>`.
- Branch: `git diff master...<branch>`.
- Nothing given: `git diff master...HEAD` plus uncommitted changes.

Read the PR description: it says whether a behaviour change is intended.

## 2. Load the criteria

Read `.github/copilot-instructions.md`, then every
`.github/instructions/*.instructions.md` whose `applyTo` glob matches a
changed file. Those files are the review policy; apply them in full. Also
follow the compatibility section of `AGENTS.md`.

## 3. Find behaviour changes

For each changed production file, work out what an existing user would see
differently. Do not stop at the diff:

- **Changed expectations.** List every edited, loosened, skipped or deleted
  expectation in `pkg/yqlib/*_test.go`, `cmd/*_test.go`, `acceptance_tests/*.sh`
  and `examples/`. Each is a potential breaking change until justified.
- **Generated docs.** Diffs under `pkg/yqlib/doc/**` (excluding `headers/`)
  come from scenario output, so changed example output there shows a
  user-visible change.
- **Shared code.** For changes to `candidate_node*.go`, printers,
  `data_tree_navigator.go`, `operation.go` precedence or the lexer, identify
  which operators or formats are reached and whether tests pin their old
  output.
- **CLI contract.** Flags and defaults in `cmd/root.go`, stdout vs stderr,
  exit codes, error text, env vars, format auto-detection and `-i` semantics.
- **Verify, don't guess.** When unsure whether output changes, build both
  versions and compare, for example `go build -o /tmp/yq-new .` on the branch
  and `git worktree add` master to build `/tmp/yq-old`. Then run the same
  expression and input through both. Use `./yq --debug-node-info` to compare
  parse trees for lexer or precedence changes.

## 4. Intentional breaking changes

If a change deliberately alters default behaviour (common for security
hardening), do not object to the change itself. Check that it follows the
established pattern:

- **Opt-out exists.** The old behaviour can be restored with a flag, as in
  `--security-allow-write-any-path` and `--security-allow-unsafe-lua-scalars`
  (`UNSAFE:` in the help text when the old behaviour is risky), or with a
  preference in the relevant `*Preferences` struct for library users.
- **Failure is discoverable.** Users hitting the new behaviour get a clear
  stderr error or warning that names the opt-out flag, not silent different
  output.
- **Pinned and covered.** Tests cover the new default and the opt-out path
  that restores the old output, ideally including an acceptance test for the
  flag.
- **Documented.** Flag help text, relevant docs under
  `pkg/yqlib/doc/operators/headers/` or `doc/usage/`, and a migration note in
  the PR description for the release notes.
- **Renames and removals** keep the old name working, using
  `MarkDeprecated` as for `--tojson` in `cmd/root.go`, and warn on stderr.

A breaking change missing any of these is a finding.

## 5. Report

Lead with findings, most severe first. Each gives file:line, what existing
usage breaks (with a concrete expression, input or command where possible),
and the mitigation needed (test to add, opt-out flag, deprecation, doc).
Separate confirmed changes (reproduced or visible in changed expectations)
from suspected ones.

End with:

**Compatibility risk: None / Low / Medium / High**: the affected behaviours,
who is impacted (for example CI scripts diffing output, users of a given
flag or format), and the requested mitigations.

If posting to GitHub, follow the AI-disclosure rule in `AGENTS.md`. Only post
when the user asks.
