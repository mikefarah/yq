# INI

Encode and decode to and from INI. Sections become maps, and keys without a section are added to the top level.

By default, both `=` and `:` are treated as key/value delimiters (matching the underlying INI parser's defaults). This can be controlled with the `--ini-key-value-delimiters` flag, which is useful when keys legitimately contain a colon, e.g. `this:key = value`.

When decoding, references such as `%(name)s` are replaced by the value of that key, from the same section or the top level. yq returns an error if this takes more than 128 MiB for a file, as a few lines could otherwise use all of the available memory. References are replaced one name at a time, and each time counts the bytes by which the value is then longer than it is in the file. Set `--security-max-expansion-bytes` to change this limit, which also applies to YAML aliases. Setting it to `-1` disables the limit for both, which is unsafe for untrusted input. Library users can set `yqlib.ConfiguredSecurityPreferences.MaxExpansionBytes`, with `MaxExpansionBytesSet` when explicitly configuring zero.

INI has no standard way to escape special characters. When encoding, yq returns an error for section names, keys and values that would add, change or hide other keys or sections when read back, e.g. names containing line breaks or keys like `[name]`. Values ending in a backslash are written as they are, although some parsers (including yq) treat this as continuing onto the next line. For the same reason, yq returns an error when the next value in the section has multiple lines.

These checks are based on how yq itself reads INI, and other parsers may read the output as intended. Use `--security-allow-unsafe-ini-encoding` to skip them and write the output anyway. This is unsafe for untrusted input, as it could add or change keys and sections.

Each document or result is checked separately, and nothing separates them in the output. If one ends in a value with a trailing backslash, the first line of the next one is joined to it when read back, which can hide or add sections. Write untrusted documents to separate files instead.

References such as `%(name)s` are written as they are, but are replaced with the value of the key `name` when read back.

See below for examples

## Parse INI: simple
Given a sample.ini file of:
```ini
[section]
key = value

```
then
```bash
yq -p=ini sample.ini
```
will output
```yaml
section:
  key: value
```

## Encode INI: simple
Given a sample.yml file of:
```yaml
section: {key: value}
```
then
```bash
yq -o=ini '.' sample.yml
```
will output
```ini
[section]
key = value
```

## Roundtrip INI: simple
Given a sample.ini file of:
```ini
[section]
key = value

```
then
```bash
yq -p=ini -o=ini sample.ini
```
will output
```ini
[section]
key = value
```

## bad ini
Given a sample.ini file of:
```ini
[section\nkey = value
```
then an error is expected:
```
bad file 'sample.yml': failed to parse INI content: unclosed section: [section\nkey = value
```

## Parse INI: key with colon
By default, the key/value delimiters are "=:", so ':' is treated the same as '=' and the key is split at the first delimiter found. See the next example for how to avoid this using `--ini-key-value-delimiters`.

Given a sample.ini file of:
```ini
[this:section]
this:line = should really work

```
then
```bash
yq -p=ini sample.ini
```
will output
```yaml
this:section:
  this: line = should really work
```

## Parse INI: key with colon, using --ini-key-value-delimiters
Keys containing a colon (e.g. Mercurial config files) are parsed correctly when ':' is removed from the key/value delimiters.

Given a sample.ini file of:
```ini
[this:section]
this:line = should really work

```
then
```bash
yq -p=ini --ini-key-value-delimiters='=' sample.ini
```
will output
```yaml
this:section:
  this:line: should really work
```

instead of
```yaml
this:section:
  this: line = should really work
```

