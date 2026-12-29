# yq — agent instructions

These are project-wide defaults. Before changing code, read any matching
`.github/instructions/*.instructions.md` files; they define additional
file-specific requirements.

## Compatibility comes first

yq is widely used in unattended scripts and CI. Treat changes to output
formatting, ordering, comments, null/empty handling, stdout/stderr, exit codes,
error text, CLI flags/defaults, environment variables, operators, and
encoder/decoder behaviour as potential breaking changes.

- Prefer opt-in behaviour changes and preserve existing names with a
  deprecation path when removing or renaming public behaviour.
- Do not weaken, skip, delete, or replace existing test expectations without
  explicit evidence. In reviews, call such changes out and ask for
  justification.
- Add regression tests for bug fixes. If existing behaviour changes, pin the
  old behaviour where possible and cover the new behaviour; explain user
  impact and migration steps when the change is intentional.
- When a default must change (for example security hardening), provide an
  opt-out that restores the old behaviour, such as
  `--security-allow-write-any-path`, and make the new failure name that flag
  on stderr.
- Never hand-edit generated documentation under `pkg/yqlib/doc/`.
- In reviews, end with **Compatibility risk: None / Low / Medium / High** and
  explain which users or scripts may be affected. The `compat-review` skill
  (`.claude/skills/compat-review/`) runs this review.

See `.github/copilot-instructions.md` and the scoped compatibility instructions
for detailed review criteria.

## Development

- Use UK English.
- Follow existing patterns and keep changes focused. Add tests and update
  directly related documentation.
- Avoid comments that merely restate self-explanatory code.
- Use `./yq --debug-node-info` when inspecting expression ASTs.
- Do not stage or commit changes.

### Build and test

Use the smallest relevant test command, then broaden validation if needed:

| Purpose | Command |
|---|---|
| Single test | `go test ./pkg/yqlib -run TestTraversePathOperatorScenarios` |
| Unit tests | `bash scripts/test.sh` or `make local test` |
| Build | `go build -o yq .` |
| Build with each `yq_no*` tag | `bash scripts/build-variations.sh` |
| Acceptance tests | Build `./yq`, then run `bash scripts/acceptance.sh` |
| Single acceptance script | Build `./yq`, then run `./acceptance_tests/flags.sh` |
| Format | `./scripts/format.sh` |
| Lint | `./scripts/check.sh lint` |
| Spelling | `bash scripts/spelling.sh` |

`make` without `local` uses Docker/Podman; use `make local <target>` when
containers are unavailable. `make local test` also runs vendor, format,
spelling, security and lint checks, so use `bash scripts/test.sh` for quick
iteration. Run spelling before raising a PR. If a tool is
missing, `bash scripts/devtools.sh` installs the development tools; add
`$HOME/go/bin` to `PATH` when needed. If Go reports inconsistent vendoring,
run `make local vendor` rather than bypassing vendor mode.

- `DEBUG=true go test ./pkg/yqlib -run <Test>` enables debug logging.
- `GOCCY=true` runs yqlib tests against the alternative goccy YAML decoder;
  scenarios opt out with `skipForGoccy`.
- Acceptance tests are shunit2 scripts and create scratch files such as
  `test.yml` in the repository root; do not treat those as fixtures.
- Running yqlib tests regenerates `pkg/yqlib/doc/**`: each page is built from
  `doc/<folder>/headers/<title>.md` plus every scenario without `skipDoc`
  (see `documentScenarios` in `operators_test.go`). Change docs by editing the
  header or scenario `description`/`subdescription`/`explanation`, then re-run
  the tests. A diff under `doc/` after a test run shows user-visible behaviour
  changed.

## Architecture

- `yq.go` calls `cmd/`, which uses cobra; `cmd/root.go` defines the flags.
  `eval` (the default) uses `StreamEvaluator` and processes each document
  separately; `eval-all`/`ea` uses `AllAtOnceEvaluator` over all documents
  from all files.
- Expression pipeline in `pkg/yqlib`: `lexer_participle.go` tokenises,
  `expression_postfix.go` converts to postfix using the precedence in
  `operation.go`, `expression_parser.go` builds an `ExpressionNode` tree, and
  `data_tree_navigator.go` (`GetMatchingNodes`) walks it, dispatching to each
  operation's `Handler` in `operator_*.go`.
- Operators take and return a `Context`: a list of matching `*CandidateNode`s
  plus variables. `CandidateNode` is the format-neutral document model; every
  decoder produces it and every encoder consumes it, so changes there affect
  all formats and operators.
- Output goes through `printer.go` with an `Encoder` and a `PrinterWriter`
  (single output, `--split-exp` multiple files, or in-place `-i` via
  `write_in_place_handler.go`).
- Optional formats have a `<format>.go`/`no_<format>.go` pair selected by the
  `yq_no<format>` build tags.
- `how-it-works.md` explains how context flows through pipes and assignment.

## yqlib implementation notes

For formats, implement the `Encoder`/`Decoder` interfaces in the format-specific
files and register them in `pkg/yqlib/format.go`. Follow neighbouring
`formatScenario` tests; keep format-specific behaviour out of
`candidate_node.go`. If adding an optional format, preserve the `yq_no*` build
tag pattern and update the small/tiny build scripts.

For operators, follow the existing `operation.go`, `lexer_participle.go`, and
`operator_*.go` patterns. Add `expressionScenario` tests using
`documentScenarios`, and document new operators in
`pkg/yqlib/doc/operators/headers/`.

Assignment/style/attribute operators that resolve an LHS target must use
`d.GetMatchingNodes(context.WritableClone(), expressionNode.LHS)`. A root-level
test will not catch a missing writable clone; cover autovivification when the
assignment is nested inside a binary operator. Existing implementations in
`operator_assign.go`, `operator_style.go`, `operator_tag.go`,
`operator_anchors_aliases.go`, and `operator_comments.go` show the pattern.

When reasoning about style merges, note that `CandidateNode.UpdateFrom` only
preserves a target's style when its tag matches the source tag and the target
already has a non-zero style.

## GitHub actions

Before any GitHub post made on the user's behalf, prominently disclose that an
AI agent generated it and is acting on the user's behalf, not the user
personally. Put this at the top of each PR, issue, review, or comment, for
example:

> Generated by an AI agent acting on the user's behalf, not the user personally.

Include a short disclosure in every inline review comment as well.
