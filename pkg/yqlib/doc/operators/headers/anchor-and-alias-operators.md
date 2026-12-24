# Anchor and Alias Operators

Use the `alias` and `anchor` operators to read and write yaml aliases and anchors. The `explode` operator normalises a yaml file (dereference (or expands) aliases and remove anchor names).

To prevent excessive memory use, `explode` and output formats that expand aliases reject documents when the estimated alias expansion exceeds 1,000,000 nodes or 128 MiB of scalar data, or when aliases form a cycle. This is the total for all the nodes expanded each time an expression is evaluated, so `explode(.[])` has the same limit as `explode(.)`. The expression is evaluated separately for each document, or once for all of the documents with `eval-all`. Printing the results in a format that expands aliases has a separate total, with the same limits, which also covers `--split-exp`. Set `--max-alias-expansion-nodes` or `--max-expansion-bytes` to change the respective limits. Setting the node limit to `-1` disables both limits; setting the byte limit to `-1` disables only the byte limit. The byte limit also applies to references such as `%(name)s` when decoding INI, and `-1` disables it there too. Cycles are always rejected. Library users can set `yqlib.ConfiguredSecurityPreferences.MaxAliasExpansionNodes` and `MaxExpansionBytes`, with the corresponding `MaxAliasExpansionNodesSet` and `MaxExpansionBytesSet` fields when explicitly configuring zero or another value. Disabling the limits is unsafe for untrusted input. The estimate is conservative and may count merge entries that are later overridden. Aliases can also count again when an expression explodes or encodes the same nodes, or copies of them, more than once. YAML output retains aliases and is not subject to these limits unless `explode` is used.

`yq` supports merge keys (like `<<: *blah`) from YAML 1.1. These are no longer part of the YAML 1.2 standard, but remain common in practice. Plain `<<:` keys are recognised as merge keys and round-trip as `<<:` without an explicit `!!merge` tag. When the source uses an explicit `!!merge` tag, that is preserved on output. Internally, when `yq` synthesises a `<<` map key (for example during merge operations), it tags the key as `!!merge` rather than `!!str`.


## NOTE --yaml-fix-merge-anchor-to-spec flag
`yq` doesn't merge anchors `<<:` to spec, in some circumstances it incorrectly overrides existing keys when the spec documents not to do that.

To minimise disruption while still fixing the issue, a flag has been added to toggle this behaviour. This will first default to false; and log warnings to users. Then it will default to true (and still allow users to specify false if needed).

This flag also enables advanced merging, like inline maps, as well as fixes to ensure when exploding a particular path, neighbours are not affect ed.

Long story short, you should be setting this flag to true.

See examples of the flag differences below, where LEGACY is with the flag off; and FIXED is with the flag on.
