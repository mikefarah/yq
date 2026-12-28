---
description: Check if a value is in a list with IN, or if a key is in a map with in
---

# In

- `IN(a, b, ...)` returns true if the value equals any of the results of the expression. Values must match exactly: there are no wildcards, and `"1"` doesn't equal `1`.
- `in(x)` returns true if the value is a key of the map `x` (or an index of the array `x`). It's the inverse of [has](https://mikefarah.gitbook.io/yq/operators/has).

These work like their `jq` namesakes, although `jq`'s `IN(source; values)` isn't supported.
