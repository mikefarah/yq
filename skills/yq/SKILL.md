---
name: yq
description: Read, edit and convert YAML, JSON, XML, TOML, HCL, INI, CSV and properties files with mikefarah's yq v4. Use when running yq or writing yq expressions, as the syntax looks like jq but differs in ways that can silently give wrong results or overwrite files.
---

# yq

See `yq --help` for flags and formats. This covers what the help doesn't. It's for [mikefarah/yq](https://github.com/mikefarah/yq) v4 (check `yq --version`), not the Python `yq`.

If yq is installed you rarely need jq, as yq handles JSON too.

## Editing with `-i`

The result of the expression replaces the file, so it must return the whole document. Put brackets around the path being assigned:

```bash
yq -i '(.items[] | select(.id == 2) | .tag) = "z"' file.yaml
```

Without the brackets, only the matching item is left in the file. Edit one file per command: with several, all the results are written to the first.

## Mistakes that don't cause an error

- `-s` splits the results into files. To slurp, use `yq ea '[.]'`.
- `-c` isn't compact output. Use `-o=json -I=0`.
- `-f` is for front matter. Use `--from-file`.
- Undefined variables, including `$ENV`, are empty.
- `==` matches wildcards: `"fred" == "f*"` is true.
- `sub` replaces every match.
- `first(f)` and `last(f)` return the element that matches `f`, not the result of `f`.
- `|` binds tighter than `,`. Use `(.a, .b) | f`.
- JSON integers above 2^53 can change, even if the expression doesn't touch them. Add `-p=yaml -o=json` to keep them.

## Syntax that differs from jq

```bash
# --arg (use env instead of strenv for --argjson)
v=bob yq '.name = strenv(v) | .name' file.yaml  # => bob

# {id: .id} and {id, tag}
yq -o=json -I=0 '.items[0] | {"id": .id}' file.yaml  # => {"id":1}
yq -o=json -I=0 '.items[0] | pick(["id", "tag"])' file.yaml  # => {"id":1,"tag":"x"}

# reduce
yq '.items[].id as $i ireduce (0; . + $i)' file.yaml  # => 3

# .a // empty
yq '.name | select(.)' file.yaml  # => fred

# type == "string"
yq '.name | tag == "!!str"' file.yaml  # => true

# merge files (ea loads them all first)
yq ea 'select(fi == 0) * select(fi == 1)' a.yaml b.yaml

# comments
yq '.count line_comment = "why"' file.yaml
```

There is no `def`, `try`, `limit` or `walk`. If an expression gets that complex, write a short program instead.

For other operators, find the page in the [docs index](https://mikefarah.gitbook.io/yq/llms.txt).
