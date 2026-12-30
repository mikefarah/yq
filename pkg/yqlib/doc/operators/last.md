# Last

Returns the last matching element in an array, or last matching value in a map.

Can be given an expression to match with, otherwise will just return the last.

## Last element of an array
Given a sample.yml file of:
```yaml
- 10
- 100
- 1
```
then
```bash
yq 'last' sample.yml
```
will output
```yaml
1
```

## Last matching element of an array
Given a sample.yml file of:
```yaml
- a: banana
- a: cat
  b: firstCat
- a: cat
  b: secondCat
- a: apple
```
then
```bash
yq 'last(.a == "cat")' sample.yml
```
will output
```yaml
a: cat
b: secondCat
```

## Last value of a map
Given a sample.yml file of:
```yaml
x:
  a: banana
y:
  a: cat
```
then
```bash
yq 'last' sample.yml
```
will output
```yaml
a: cat
```

## Update the last element
Given a sample.yml file of:
```yaml
a:
  - 1
  - 2
  - 3
```
then
```bash
yq '(.a | last) = 9' sample.yml
```
will output
```yaml
a:
  - 1
  - 2
  - 9
```

