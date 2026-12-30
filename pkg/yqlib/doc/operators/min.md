# Min

Computes the minimum among an incoming sequence of scalar values.

Use `min_by(exp)` to get the element with the smallest result for an expression (e.g. a subfield). It compares in the same order as `sort_by`.

## Minimum int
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
yq 'min' sample.yml
```
will output
```yaml
6
```

## Minimum string
Given a sample.yml file of:
```yaml
- foo
- bar
- baz
```
then
```bash
yq 'min' sample.yml
```
will output
```yaml
bar
```

## Minimum of empty
Given a sample.yml file of:
```yaml
[]
```
then
```bash
yq 'min' sample.yml
```
will output
```yaml
```

## Smallest by a field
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
yq 'min_by(.a)' sample.yml
```
will output
```yaml
a: 1
b: y
```

