---
description: Check if a value is in a list with in_values (IN), or if a key is in a map with in_keys (in)
---

# In

These are two different operators:

- `in_values(a, b, ...)` returns true if the value equals `a` or `b`. Values must match exactly: there are no wildcards, and `"1"` doesn't equal `1`.
- `in_keys(x)` returns true if the value is a key of the map `x` (or an index of the array `x`). It's the inverse of [has](https://mikefarah.gitbook.io/yq/operators/has).

You can also use their `jq` names: `IN` for `in_values`, and `in` for `in_keys`. Note that `jq`'s `IN(source; values)` isn't supported.
