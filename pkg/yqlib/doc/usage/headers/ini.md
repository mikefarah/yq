# INI

Encode and decode to and from INI. Sections become maps, and keys without a section are added to the top level.

By default, both `=` and `:` are treated as key/value delimiters (matching the underlying INI parser's defaults). This can be controlled with the `--ini-key-value-delimiters` flag, which is useful when keys legitimately contain a colon, e.g. `this:key = value`.

INI has no standard way to escape special characters. When encoding, yq returns an error for section names, keys and values that would add, change or hide other keys or sections when read back, e.g. names containing line breaks or keys like `[name]`. Values ending in a backslash are written as they are, although some parsers (including yq) treat this as continuing onto the next line. For the same reason, yq returns an error when the next value in the section has multiple lines.

These checks are based on how yq itself reads INI, and other parsers may read the output as intended. Use `--security-allow-unsafe-ini-encoding` to skip them and write the output anyway. This is unsafe for untrusted input, as it could add or change keys and sections.

Each document or result is checked separately, and nothing separates them in the output. If one ends in a value with a trailing backslash, the first line of the next one is joined to it when read back, which can hide or add sections. Write untrusted documents to separate files instead.

References such as `%(name)s` are written as they are, but are replaced with the value of the key `name` when read back.

See below for examples
