# TOML

Encode and decode to and from TOML.

Numeric keys that index into an existing array pad any gaps with nulls. To prevent excessive memory use, `yq` returns an error when a file needs more than 100,000 of these padding elements in total. Set `--security-max-array-padding-nodes` to change the limit; `-1` disables it (unsafe for untrusted input).
