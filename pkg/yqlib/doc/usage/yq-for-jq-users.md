# yq for jq users

`yq` uses `jq` like syntax, but it isn't a drop in replacement. This page covers the differences you are most likely to run into.

## Do you need both?

If you have `yq`, you probably don't need `jq`. `yq` handles JSON as well as YAML, XML, TOML and more, and covers most of what people use `jq` for: reading, filtering, updating, merging and reshaping data.

`jq` is still the better choice if you:
- already have `jq` scripts that work
- need its more advanced features, like custom functions (though if it's getting that complex, consider using a programming language instead)
- are processing very large JSON files, as `yq` is slower and uses more memory

### Large numbers in JSON

`yq` can change JSON integers above 9007199254740992 (2^53), such as 64 bit ids, even if your expression doesn't touch them. `jq` 1.7 and later keeps them as they are. To keep them in `yq`, read the file as YAML and write it as JSON:

```bash
echo '{"id": 1234567890123456789}' | yq -p=yaml -o=json -I=0 '.'  # => {"id":1234567890123456789}
```

## Flags

Some flags have the same name in both tools, but do different things:

| Flag | In `jq` | In `yq` | `yq` equivalent |
|---|---|---|---|
| `-s` | read all the inputs into an array | split the results into separate files | `yq ea '[.]'` |
| `-c` | compact output | compact YAML sequence indentation | `-o=json -I=0` |
| `-f` | read the expression from a file | process front matter | `--from-file` |

`--arg` and `--argjson` don't exist. Use environment variables instead; `strenv` always gives you a string, and `env` parses the value:

```bash
v=bob yq '.name = strenv(v)' file.yaml
v=5 yq '.count = env(v)' file.yaml
```

When the output is JSON (the default for `.json` files) strings are printed with quotes, like `jq`. Use `-r` to remove them. When the output is YAML, they are unwrapped by default.

## Updating files in place

`-i` updates the file with the result of the expression, so make sure the expression returns the whole document. Put brackets around the path you are updating:

```bash
yq -i '(.items[] | select(.id == 2) | .tag) = "z"' file.yaml
```

Without the brackets, the result is only the matching item, and that is all that will be left in the file.

Only the first file is updated. If you give `-i` several files, the results for all of them are written to the first one, so run `yq` once per file.

## Operators

| `jq` | `yq` |
|---|---|
| `reduce .[] as $i (0; . + $i)` | `.[] as $i ireduce (0; . + $i)` |
| `{id: .id}` | `{"id": .id}` |
| `{id, tag}` | `pick(["id", "tag"])` |
| `first`, `last` | `.[0]`, `.[-1]` |
| `limit(2; .[])` | `.[:2] \| .[]` |
| `add` (numbers) | `.[] as $i ireduce (0; . + $i)` |
| `any(f)`, `all(f)` | `any_c(f)`, `all_c(f)` |
| `min_by(f)`, `max_by(f)` | `sort_by(f) \| .[0]`, `sort_by(f) \| .[-1]` |
| `.a // empty` | `.a \| select(.)` |
| `gsub("a"; "b")` | `sub("a", "b")` |
| `ltrimstr("a")` | `sub("^a", "")` |
| `ascii_downcase`, `ascii_upcase` | `downcase`, `upcase` |
| `tojson` | `to_json(0)` |
| `type == "string"` | `tag == "!!str"` |
| `$ENV.HOME`, `env.HOME` | `strenv(HOME)` |
| `paths` | `.. \| path` |

`def`, `try`/`catch` and `walk` are not supported.

## Update matching items
The brackets around the path make the expression return the whole document.

Given a sample.yml file of:
```yaml
name: fred
items:
  - id: 1
    tag: x
  - id: 2
    tag: y
```
then
```bash
yq '(.items[] | select(.id == 2) | .tag) = "z"' sample.yml
```
will output
```yaml
name: fred
items:
  - id: 1
    tag: x
  - id: 2
    tag: z
```

## Update matching items, without the brackets
Only the matching item is returned. Don't use this with `-i`, as the rest of the file would be lost.

Given a sample.yml file of:
```yaml
name: fred
items:
  - id: 1
    tag: x
  - id: 2
    tag: y
```
then
```bash
yq '.items[] | select(.id == 2) | .tag = "z"' sample.yml
```
will output
```yaml
id: 2
tag: z
```

## Use a variable from the shell
Instead of `--arg`.

Given a sample.yml file of:
```yaml
name: fred
```
then
```bash
new_name="bob" yq '.name = strenv(new_name)' sample.yml
```
will output
```yaml
name: bob
```

## Undefined variables are empty
`jq` fails when a variable isn't defined. `yq` treats it as having no value, so this leaves the document as it was.

Given a sample.yml file of:
```yaml
name: fred
```
then
```bash
yq '.name = $oops' sample.yml
```
will output
```yaml
name: fred
```

## Reduce
The collection goes first, and the operator is called `ireduce`. See [reduce](https://mikefarah.gitbook.io/yq/operators/reduce).

Given a sample.yml file of:
```yaml
name: fred
items:
  - id: 1
    tag: x
  - id: 2
    tag: y
```
then
```bash
yq '.items[].id as $i ireduce (0; . + $i)' sample.yml
```
will output
```yaml
3
```

## Create a map
Keys need quotes.

Given a sample.yml file of:
```yaml
name: fred
items:
  - id: 1
    tag: x
  - id: 2
    tag: y
```
then
```bash
yq '.items[] | {"id": .id}' sample.yml
```
will output
```yaml
id: 1
id: 2
```

## Pick some of the keys
Instead of `{id}`.

Given a sample.yml file of:
```yaml
name: fred
items:
  - id: 1
    tag: x
  - id: 2
    tag: y
```
then
```bash
yq '.items[0] | pick(["id"])' sample.yml
```
will output
```yaml
id: 1
```

## Equals matches wildcards
`*` and `?` on the right hand side are wildcards. See [equals](https://mikefarah.gitbook.io/yq/operators/equals).

Given a sample.yml file of:
```yaml
name: fred
```
then
```bash
yq '.name == "f*"' sample.yml
```
will output
```yaml
true
```

## Sub replaces every match
This is the same as `gsub` in `jq`. The arguments can be separated by `,` or `;`.

Given a sample.yml file of:
```yaml
a-b-c
```
then
```bash
yq 'sub("-", "_")' sample.yml
```
will output
```yaml
a_b_c
```

## Union needs brackets before a pipe
In `yq`, `|` binds more tightly than `,`. Without the brackets, only the second value is piped.

Given a sample.yml file of:
```yaml
a: 1
b: 2
```
then
```bash
yq '(.a, .b) | . + 1' sample.yml
```
will output
```yaml
2
3
```

