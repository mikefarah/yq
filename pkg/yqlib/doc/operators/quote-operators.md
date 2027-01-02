---
description: Add or remove quotes with double_quote, single_quote and unquote
---

# Quote Operators

Return a copy of a value with different quotes. The original is not changed.

| Operator | Also accepted | Same as |
|---|---|---|
| `double_quote` | `doublequote`, `dq` | `style="double"` |
| `single_quote` | `singlequote`, `sq` | `style="single"` |
| `unquote` | `uq` | `style=""` |

Give the value in brackets, e.g. `dq("x")`, or pipe it in, e.g. `.a |= dq`. Assigning the
result also replaces the quotes of the target, e.g. `.a = dq("x")`.

- In YAML, `unquote` keeps quotes that are needed, e.g. around the string `"true"`.
- Quoting a number, boolean or null makes it text in YAML, e.g. `dq(5)` is written as `"5"`.
- When editing HCL, `unquote` turns text into an expression, and makes an escaped `$${` a live `${`. See [HCL](../usage/hcl.md).
- Use `.. |= dq` to quote every value, or `... |= dq` to include the keys.
- Maps, arrays, aliases and merge keys (`<<`) are left as they are, so `.m |= dq` does nothing when `.m` is a map.
  Use `.m[] |= dq` for the values directly in it, or `(.m | ..) |= dq` for everything in it.

See [style](style.md) for other styles, such as `literal` and `folded`.

## Quote new values
Given a sample.yml file of:
```yaml
tags:
  - a
```
then
```bash
yq '.tags += [dq("b"), sq("c")] | .name = dq("test")' sample.yml
```
will output
```yaml
tags:
  - a
  - "b"
  - 'c'
name: "test"
```

## Quote existing values
Given a sample.yml file of:
```yaml
a: cat
b:
  - x
  - y
```
then
```bash
yq '.a |= double_quote | .b[] |= single_quote' sample.yml
```
will output
```yaml
a: "cat"
b:
  - 'x'
  - 'y'
```

## Remove quotes
Quotes that YAML needs are kept.

Given a sample.yml file of:
```yaml
a: "cat"
b: "true"
c: 'x: y'
```
then
```bash
yq '.[] |= unquote' sample.yml
```
will output
```yaml
a: cat
b: "true"
c: 'x: y'
```

## Quote every value
Use `...` instead of `..` to quote the keys too.

Given a sample.yml file of:
```yaml
a: cat
b:
  - x
  - 5
```
then
```bash
yq '.. |= dq' sample.yml
```
will output
```yaml
a: "cat"
b:
  - "x"
  - "5"
```

## The original is not changed
Given a sample.yml file of:
```yaml
c: "x"
```
then
```bash
yq '.new = unquote(.c)' sample.yml
```
will output
```yaml
c: "x"
new: x
```

