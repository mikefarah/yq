---
name: yq
description: Read, query, edit and convert YAML, JSON, XML, TOML, HCL, INI, CSV and properties files with mikefarah's yq v4. Use when running yq or writing yq expressions, especially if you know jq, as the syntax looks similar but differs in ways that can silently give wrong results or overwrite files.
---

# yq

yq uses jq-like syntax, but it isn't jq. Check expressions against the differences below rather than assuming jq syntax works.

First check which yq is installed. `yq --version` should mention `mikefarah/yq` and version 4. The Python `yq` is a different tool that wraps jq, and this skill doesn't apply to it.

The examples use this `file.yaml`:

```yaml
name: fred
count: 3
items:
  - id: 1
    tag: x
  - id: 2
    tag: y
```

`file.json` is `{"name": "fred", "ids": [1, 2]}`.

## Use yq for JSON too

If yq is installed, you rarely need jq as well: yq reads and writes JSON along with the other formats, so don't install jq or pipe yq into it for everyday queries and edits. Use jq for existing jq scripts, or for very large JSON files, where yq is slower and uses more memory. If an expression needs custom functions or gets hard to read, write a short program instead.

## Editing files safely

`-i` writes the result of the expression back to the file, so the expression must return the whole document. Put brackets around the path being assigned:

```bash
yq -i '(.items[] | select(.id == 2) | .tag) = "z"' file.yaml
yq -i 'del(.items[] | select(.id == 1))' file.yaml
```

- **Never** write `yq -i '.items[] | select(.id == 2) | .tag = "z"' file.yaml`. Without the brackets the result is only the matching item, and it replaces the entire file.
- Run the expression without `-i` first and check that the whole document is printed.
- Edit one file per command. `yq -i '...' a.yaml b.yaml` writes the results for **both** files into `a.yaml`.
- Comments are kept, but some whitespace and blank lines may change. Review the diff.

## Large numbers in JSON

yq can change JSON integers above 9007199254740992 (2^53), such as 64-bit IDs, even when the expression doesn't touch them. If a JSON file may contain them, add `-p=yaml -o=json`, including with `-i`:

```bash
echo '{"id": 1234567890123456789}' | yq -p=yaml -o=json -I=0 '.'  # => {"id":1234567890123456789}
```

## Mistakes that don't cause an error

These all exit with 0:

- **`-s` isn't slurp.** It splits the results into separate files on disk. Use `yq ea '[.]'` to slurp.
- **`-c` isn't compact output.** Use `-o=json -I=0`.
- **`-f` isn't "from file".** It's for front matter. Use `--from-file`.
- **Undefined variables are empty.** `.name = $typo` changes nothing, and `$ENV.HOME` prints nothing.
- **JSON strings keep their quotes** when the output is JSON, which is the default for `.json` files. Use `-r` for raw text.
- **`==` matches wildcards.** `"fred" == "f*"` is true.
- **`sub` replaces every match**, like jq's `gsub`.
- **`,` binds more loosely than `|`.** Use `(1, 2) | . + 1`, not `1, 2 | . + 1`.
- **Missing paths return `null`.** Use `-e` to exit with 1 when the result is null, false or missing.

## yq equivalents of jq syntax

```bash
# --arg v bob '.name = $v' (the value is always a string)
v=bob yq '.name = strenv(v) | .name' file.yaml  # => bob

# --argjson v 5 '.count = $v' (the value is parsed)
v=5 yq '.count = env(v) | .count' file.yaml  # => 5

# -c
yq -o=json -I=0 '.items[0]' file.yaml  # => {"id":1,"tag":"x"}

# {id: .id} needs quoted keys
yq -o=json -I=0 '.items[0] | {"id": .id}' file.yaml  # => {"id":1}

# {id, tag}
yq -o=json -I=0 '.items[0] | pick(["id", "tag"])' file.yaml  # => {"id":1,"tag":"x"}

# reduce .items[].id as $i (0; . + $i)
yq '.items[].id as $i ireduce (0; . + $i)' file.yaml  # => 3

# last
yq '.items[-1].id' file.yaml  # => 2

# first
yq '.items[0].id' file.yaml  # => 1

# any(.id == 1), and all_c for all
yq '.items | any_c(.id == 1)' file.yaml  # => true

# min_by(.id)
yq '.items | sort_by(.id) | .[0].tag' file.yaml  # => x

# ascii_upcase, and downcase for ascii_downcase
yq '.name | upcase' file.yaml  # => FRED

# gsub("f"; "g")
yq '.name | sub("f", "g")' file.yaml  # => gred

# ltrimstr("f")
yq '.name | sub("^f", "")' file.yaml  # => red

# tojson on one line
yq -r '.ids | to_json(0)' file.json  # => [1,2]

# type == "string"
yq '.name | tag == "!!str"' file.yaml  # => true
```

There is no `def`, `try`/`catch`, `empty`, `limit`, `walk`, `paths` or `index`. For `.a // empty`, use `.a | select(.)`.

## Several files or documents

`yq` runs the expression on each document separately. `yq ea` (`eval-all`) loads all of them first, so use it to combine files:

```bash
# deep merge, b.yaml wins
yq ea 'select(fi == 0) * select(fi == 1)' a.yaml b.yaml

# collect every document into one array
yq ea '[.]' a.yaml b.yaml
```

`*` replaces arrays. Use `*+` to append them.

## Converting

The format is detected from the file extension. Set it when reading from stdin, which is treated as YAML:

```bash
yq -o=json '.' file.yaml
yq -o=yaml -P '.' file.json
cat file.json | yq -p=json -o=json -I=0 '.ids'  # => [1,2]
```

`-p` and `-o` accept yaml, json, xml, toml, hcl, ini, csv, tsv, props and more. See `yq --help`.

## More help

- [yq for jq users](https://mikefarah.gitbook.io/yq/usage/yq-for-jq-users)
- [Documentation index](https://mikefarah.gitbook.io/yq/llms.txt), with a page of examples for each operator
