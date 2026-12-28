---
description: Check if a value is in a list with IN, or if a key is in a map with in
---

# In

- `IN(a, b, ...)` returns true if the value equals any of the results of the expression. Values must match exactly: there are no wildcards, and `"1"` doesn't equal `1`.
- `in(x)` returns true if the value is a key of the map `x` (or an index of the array `x`). It's the inverse of [has](https://mikefarah.gitbook.io/yq/operators/has).

These work like their `jq` namesakes, although `jq`'s `IN(source; values)` isn't supported.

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
yq 'map(select(.type | IN("Tool", "Food")))' sample.yml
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
yq 'IN(["Tool", "Food"][])' sample.yml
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
yq '. as $doc | .pets[] | select(IN($doc.allowed[]))' sample.yml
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
yq 'map(select(.type | IN("Tool", "Food") | not))' sample.yml
```
will output
```yaml
- item: Rose
  type: Flower
```

## Check if a value is a key of a map
Given a sample.yml file of:
```yaml
colours:
  red: ff0000
  blue: 0000ff
wanted:
  - red
  - green
```
then
```bash
yq '. as $doc | .wanted[] | in($doc.colours)' sample.yml
```
will output
```yaml
true
false
```

## Check if a value is an index of an array
Note that `in` doesn't look at the values of an array, use `IN` for that.

Given a sample.yml file of:
```yaml
- 0
- 5
```
then
```bash
yq '.[] | in(["cat", "dog"])' sample.yml
```
will output
```yaml
true
false
```

