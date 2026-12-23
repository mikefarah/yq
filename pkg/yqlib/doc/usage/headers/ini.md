# INI

Encode and decode to and from INI. Sections become maps, and keys without a section are added to the top level.

By default, both `=` and `:` are treated as key/value delimiters (matching the underlying INI parser's defaults). This can be controlled with the `--ini-key-value-delimiters` flag, which is useful when keys legitimately contain a colon, e.g. `this:key = value`.

INI has no standard way to escape special characters. When encoding, yq returns an error for section names, keys and values that would add, change or hide other keys or sections when read back, e.g. names containing line breaks or keys like `[name]`. Values ending in a backslash are written as they are, although some parsers (including yq) treat this as continuing onto the next line.

See below for examples
