# Traverse (Read)

This is the simplest (and perhaps most used) operator. It is used to navigate deeply into yaml structures.


## Array padding limit
Traversing to an index beyond the end of an array pads the array with nulls. To prevent excessive memory use, `yq` returns an error when reaching an index would add more than 100,000 padding elements. Each evaluation of an expression can add up to 10 times that limit in total. Set `--max-array-padding-nodes` to change the limit; `-1` disables it (unsafe for untrusted input). Library users can set `yqlib.ConfiguredSecurityPreferences.MaxArrayPaddingNodes`.

## Merge anchors and `--yaml-fix-merge-anchor-to-spec`
Merge anchors (`<<:`) follow the [YAML merge key spec](https://yaml.org/type/merge.html): a map's own keys always take precedence over merged ones, wherever the `<<` is, and earlier maps in a merge list take precedence over later ones. Assigning to a key, or deleting it, changes the map that its value comes from. Splatting a map (`.map[]`) lists the keys it merges first.

`yq` used to override a map's own keys with merged values when the `<<` came after them. Use `--yaml-fix-merge-anchor-to-spec=false` to restore that legacy behaviour.

See the examples below, where those marked LEGACY are with the flag set to false.

