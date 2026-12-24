# Anchor and Alias Operators

Use the `alias` and `anchor` operators to read and write yaml aliases and anchors. The `explode` operator normalises a yaml file (dereference (or expands) aliases and remove anchor names).

To prevent excessive memory use, `explode` and output formats that expand aliases return an error when the aliases would create more than about 1,000,000 nodes or 128 MiB of data. With `eval-all`, all of the files share these limits. Use `--max-alias-expansion-nodes` and `--max-expansion-bytes` to change them. Setting either to `-1` disables that limit, which is unsafe for untrusted input. Aliases that form a cycle are always rejected. Library users can set `MaxAliasExpansionNodes` and `MaxExpansionBytes` in `yqlib.ConfiguredSecurityPreferences`, with the matching `...Set` field to use zero.

`yq` supports merge keys (like `<<: *blah`) from YAML 1.1. These are no longer part of the YAML 1.2 standard, but remain common in practice. Plain `<<:` keys are recognised as merge keys and round-trip as `<<:` without an explicit `!!merge` tag. When the source uses an explicit `!!merge` tag, that is preserved on output. Internally, when `yq` synthesises a `<<` map key (for example during merge operations), it tags the key as `!!merge` rather than `!!str`.


## Merge anchors and `--yaml-fix-merge-anchor-to-spec`
Merge anchors (`<<:`) follow the [YAML merge key spec](https://yaml.org/type/merge.html): a map's own keys always take precedence over merged ones, wherever the `<<` is, and earlier maps in a merge list take precedence over later ones. A quoted `"<<"` is an ordinary key. Inline maps can be merged too, and exploding one path does not affect its neighbours.

`yq` used to override a map's own keys with merged values when the `<<` came after them. Use `--yaml-fix-merge-anchor-to-spec=false` to restore that legacy behaviour.

See the examples below, where those marked LEGACY are with the flag set to false.
