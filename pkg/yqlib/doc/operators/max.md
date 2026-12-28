# Max

Computes the maximum among an incoming sequence of scalar values.

Use `max_by(exp)` to get the element with the largest result for an expression (e.g. a subfield). It compares in the same order as `sort_by`.

## Maximum int
Given a sample.yml file of:
```yaml
- 99
- 16
- 12
- 6
- 66
```
then
```bash
yq 'max' sample.yml
```
will output
```yaml
99
```

## Maximum string
Given a sample.yml file of:
```yaml
- foo
- bar
- baz
```
then
```bash
yq 'max' sample.yml
```
will output
```yaml
foo
```

## Maximum of empty
Given a sample.yml file of:
```yaml
[]
```
then
```bash
yq 'max' sample.yml
```
will output
```yaml
```

## Largest by a field
Given a sample.yml file of:
```yaml
- a: 2
  b: x
- a: 1
  b: y
- a: 1
  b: z
- a: 2
  b: w
```
then
```bash
yq 'max_by(.a)' sample.yml
```
will output
```yaml
a: 2
b: w
```

