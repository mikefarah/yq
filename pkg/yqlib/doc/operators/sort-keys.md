# Sort Keys

The Sort Keys operator sorts maps by their keys (based on their string value). This operator does not do anything to arrays or scalars (so you can easily recursively apply it to all maps).

Sort is particularly useful for diffing two different yaml documents:

```bash
yq -i -P 'sort_keys(..)' file1.yml
yq -i -P 'sort_keys(..)' file2.yml
diff file1.yml file2.yml
```

To sort all the keys of the output, whatever the expression is, use the `--sort-keys` (`-S`) flag instead:

```bash
diff <(yq -S -P file1.yml) <(yq -S -P file2.yml)
```

When writing YAML, the flag gives an error if sorting would put an alias before its anchor. Use `explode(.)` to expand the aliases first.

Merge keys (`<<`) are sorted like any other key. The YAML spec gives their position no meaning, but `yq` does unless `--yaml-fix-merge-anchor-to-spec` is set: sorting `{k: 3, <<: *x}` to `{<<: *x, k: 3}` changes which `k` it uses. Use `explode(.)` first to keep the values as `yq` reads them now.

The order of elements can matter in XML, so sorting may change what a document means.

Note that the `sort_keys` operator does not yet consider anchors when sorting by keys - this may result in invalid yaml documents if you are using merge anchors.

For more advanced sorting, you can use the [sort_by](https://mikefarah.gitbook.io/yq/operators/sort) function on a map, and give it a custom function like `sort_by(key | downcase)`.


## Sort keys of map
Given a sample.yml file of:
```yaml
c: frog
a: blah
b: bing
```
then
```bash
yq 'sort_keys(.)' sample.yml
```
will output
```yaml
a: blah
b: bing
c: frog
```

## Sort keys recursively
Note the array elements are left unsorted, but maps inside arrays are sorted

Given a sample.yml file of:
```yaml
bParent:
  c: dog
  array:
    - 3
    - 1
    - 2
aParent:
  z: donkey
  x:
    - c: yum
      b: delish
    - b: ew
      a: apple
```
then
```bash
yq 'sort_keys(..)' sample.yml
```
will output
```yaml
aParent:
  x:
    - b: delish
      c: yum
    - a: apple
      b: ew
  z: donkey
bParent:
  array:
    - 3
    - 1
    - 2
  c: dog
```

