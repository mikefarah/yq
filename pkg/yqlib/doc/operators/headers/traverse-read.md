# Traverse (Read)

This is the simplest (and perhaps most used) operator. It is used to navigate deeply into yaml structures.


## Array padding limit
Traversing to an index beyond the end of an array pads the array with nulls. To prevent excessive memory use, `yq` returns an error when reaching an index would add more than 100,000 padding elements. Each evaluation of an expression can add up to 10 times that limit in total.

Simply reading an index, e.g. `.a[150000]` or `.a[150000] // "default"`, does not count towards the limit. It does count when the expression goes on to use the padded array, e.g. `.a[150000] = 1` or `select(.a[150000] == null)`, when `--split-exp` is used, and when library users evaluate nodes directly (e.g. `EvaluateNodes`).

Set `--max-array-padding-nodes` to change the limit; `-1` disables it (unsafe for untrusted input). Library users can set `yqlib.ConfiguredSecurityPreferences.MaxArrayPaddingNodes`.

## NOTE --yaml-fix-merge-anchor-to-spec flag
`yq` doesn't merge anchors `<<:` to spec, in some circumstances it incorrectly overrides existing keys when the spec documents not to do that.

To minimise disruption while still fixing the issue, a flag has been added to toggle this behaviour. This will first default to false; and log warnings to users. Then it will default to true (and still allow users to specify false if needed)

See examples of the flag differences below, where LEGACY is the flag off; and FIXED is with the flag on.

