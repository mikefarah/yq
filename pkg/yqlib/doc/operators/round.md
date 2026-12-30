# Round

Use `round`, `floor` and `ceil` to turn numbers into integers, and `abs` to remove the sign.

- `round` goes to the nearest integer, and halves are rounded away from zero
- `floor` rounds down
- `ceil` rounds up

Integers are left as they are. Numbers in strings need to be converted with [to_number](https://mikefarah.gitbook.io/yq/operators/to_number) first.

## Round to the nearest integer
Given a sample.yml file of:
```yaml
- 1.4
- 2.5
- -2.5
- 4
```
then
```bash
yq '.[] |= round' sample.yml
```
will output
```yaml
- 1
- 3
- -3
- 4
```

## Round down
Given a sample.yml file of:
```yaml
- 1.7
- -1.2
```
then
```bash
yq '.[] |= floor' sample.yml
```
will output
```yaml
- 1
- -2
```

## Round up
Given a sample.yml file of:
```yaml
- 1.2
- -1.7
```
then
```bash
yq '.[] |= ceil' sample.yml
```
will output
```yaml
- 2
- -1
```

## Absolute value
Removes the sign.

Given a sample.yml file of:
```yaml
- -1
- -2.50
- 3
```
then
```bash
yq '.[] |= abs' sample.yml
```
will output
```yaml
- 1
- 2.50
- 3
```

## Round to two decimal places
Given a sample.yml file of:
```yaml
a: 3.14159
```
then
```bash
yq '.a * 100 | round | . / 100' sample.yml
```
will output
```yaml
3.14
```

