# yq review instructions

yq has millions of users, many running it unattended in CI/CD. Existing behaviour must not change disruptively. Use UK English spelling.

## Backward compatibility (highest priority)

Treat these as potential breaking changes:

- Output changes: formatting, whitespace, indentation, comments, quoting, key ordering, null/empty handling.
- Changed stdout/stderr split, exit codes, or error message text.
- Removed or renamed CLI flags, operators, formats, or env vars; changed flag defaults.
- Changed operator semantics, or encoder/decoder behaviour.
- New default behaviour that should be opt-in (flag or preference).
- Removal without a deprecation path (keep the old name working, warn on stderr, document, remove in a later major release).

## Tests as a compatibility signal

1. **Modified expectations:** call out any update, loosening, skip or deletion of an existing expectation in `pkg/yqlib/*_test.go`, `cmd/*_test.go`, `acceptance_tests/*.sh`, or doc-driven scenarios (`expected` in `expressionScenario`/`formatScenario`, which generate `pkg/yqlib/doc/**`). Treat it as a potential breaking change and ask for evidence; "the test was wrong" is not enough.
2. **Coverage gaps:** if behaviour changes and no test covers the old behaviour, suggest characterisation tests pinning the old (and any new opt-in) behaviour first.
3. **Bug fixes** must include a new test that fails without the fix.

## Intentional behaviour changes

If the PR states the change is the purpose, do not object to the change itself. Check that the old behaviour is pinned by a test, changed expectations match only the stated intent, the change is opt-in or has an opt-out flag/preference restoring the old behaviour (named in the new error or warning on stderr), its user impact and migration path are explained, and a verdict is still given (usually Medium or High).

## Required verdict

Generated docs under `pkg/yqlib/doc/` must not be hand-edited to hide a behaviour change.

End every review with **Compatibility risk: None / Low / Medium / High**, listing affected behaviours, who may be impacted (for example CI scripts parsing output), and requested mitigations.

Scoped rules for specific paths live in `.github/instructions/`; keep them consistent with this file and `AGENTS.md`.
