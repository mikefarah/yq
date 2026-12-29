---
description: Check if a value is in a list with in_values (IN), or if a key is in a map with in_keys (in)
---

# In

These are two different operators:

- `in_values(a, b, ...)` returns true if the value equals `a` or `b`. Values must match exactly: there are no wildcards, and `"1"` doesn't equal `1`.
- `in_keys(x)` returns true if the value is a key of the map `x` (or an index of the array `x`). It's the inverse of [has](https://mikefarah.gitbook.io/yq/operators/has).

You can also use their `jq` names: `IN` for `in_values`, and `in` for `in_keys`. Note that `jq`'s `IN(source; values)` isn't supported.

## in_values checks the values
`Tom` is one of the values in `pets`.

Given a sample.yml file of:
```yaml
pets:
  cat: Tom
  dog: Rex
find:
  - cat
  - Tom
```
then
```bash
yq '. as $doc | .find[] | select(in_values($doc.pets[]))' sample.yml
```
will output
```yaml
Tom
```

## in_keys checks the keys
With the same data, `cat` is one of the keys of `pets`. Note there's no `[]`, as `in_keys` takes the map itself.

Given a sample.yml file of:
```yaml
pets:
  cat: Tom
  dog: Rex
find:
  - cat
  - Tom
```
then
```bash
yq '. as $doc | .find[] | select(in_keys($doc.pets))' sample.yml
```
will output
```yaml
cat
```

## Select items with one of several values
Given a sample.yml file of:
```yaml
- item: Pizza
  type: Food
- item: Rose
  type: Flower
- item: Hammer
  type: Tool
```
then
```bash
yq 'map(select(.type | in_values("Tool", "Food")))' sample.yml
```
will output
```yaml
- item: Pizza
  type: Food
- item: Hammer
  type: Tool
```

## Check against an array
Use `[]` to check against each of the array's elements. Without it, the value is compared with the array as a whole.

Given a sample.yml file of:
```yaml
Food
```
then
```bash
yq 'in_values(["Tool", "Food"][])' sample.yml
```
will output
```yaml
true
```

## Check against an array in the document
The expression in the brackets is run against the value being checked, so use a variable to refer to the rest of the document.

Given a sample.yml file of:
```yaml
allowed:
  - cat
  - dog
pets:
  - dog
  - fish
```
then
```bash
yq '. as $doc | .pets[] | select(in_values($doc.allowed[]))' sample.yml
```
will output
```yaml
dog
```

## Select items without any of the values
Given a sample.yml file of:
```yaml
- item: Pizza
  type: Food
- item: Rose
  type: Flower
- item: Hammer
  type: Tool
```
then
```bash
yq 'map(select(.type | in_values("Tool", "Food") | not))' sample.yml
```
will output
```yaml
- item: Rose
  type: Flower
```

## Check if a value is an index of an array
Note that `in_keys` doesn't look at the values of an array, use `in_values` for that.

Given a sample.yml file of:
```yaml
- 0
- 5
```
then
```bash
yq '.[] | in_keys(["cat", "dog"])' sample.yml
```
will output
```yaml
true
false
```

