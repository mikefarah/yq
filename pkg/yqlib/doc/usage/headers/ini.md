# INI

Encode and decode to and from INI. Sections become maps, and keys without a section are added to the top level.

By default, both `=` and `:` are treated as key/value delimiters (matching the underlying INI parser's defaults). This can be controlled with the `--ini-key-value-delimiters` flag, which is useful when keys legitimately contain a colon, e.g. `this:key = value`.

When decoding, references such as `%(name)s` are replaced by the value of that key, from the same section or the top level. yq returns an error if they add more than 10MB to a file, as a few lines could otherwise use all of the available memory. This limit can be changed with `--ini-max-expansion-size`.

See below for examples
