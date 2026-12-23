# JSON

Encode and decode to and from JSON. Supports multiple JSON documents in a single file (e.g. NDJSON).

Note that YAML is a superset of (single document) JSON - so you don't have to use the JSON parser to read JSON when there is only one JSON document in the input. You will probably want to pretty print the result in this case, to get idiomatic YAML styling.

`yq` returns an error when JSON maps and arrays are nested more than 10,000 levels deep, both when reading JSON (`-p=json`) and when writing it (`-o=json`, `to_json` and `@json`). Set `--max-nesting-depth` to change the limit, which also applies to XML and HCL; `-1` disables it (unsafe for untrusted input).

`from_json` and `@jsond` use the YAML parser, which has its own fixed limit of 10,000 levels.
