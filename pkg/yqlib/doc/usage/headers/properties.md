# Properties

Encode/Decode/Roundtrip to/from a property file. Line comments on value nodes will be copied across.

By default, empty maps and arrays are not encoded - see below for an example on how to encode a value for these.

Numeric keys are decoded as array indices, and gaps are padded with nulls. To prevent excessive memory use, `yq` returns an error when a file needs more than 100,000 of these padding elements for a single array index, or more than 200,000 in total. Everything decoded by `from_props` and `load_props` within one evaluation of an expression shares a single total. Set `--max-array-padding-nodes` to change the limit; `-1` disables it (unsafe for untrusted input).
