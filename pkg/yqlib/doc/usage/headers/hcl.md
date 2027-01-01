# HCL

Encode and decode to and from [HashiCorp Configuration Language (HCL)](https://github.com/hashicorp/hcl).

HCL is commonly used in HashiCorp tools like Terraform for configuration files. The yq HCL encoder and decoder support:
- Blocks and attributes
- String interpolation and expressions (preserved without quotes)
- Comments (leading, head, and line comments)
- Nested structures (maps and lists)
- Syntax colorisation when enabled

To prevent excessive resource use, `yq` returns an error when HCL is nested more than 10,000 levels deep. Blocks, block
labels, brackets and interpolations each count as a level, as do chained operators, indexes and template directives
within an expression. Set `--max-nesting-depth` to change the limit, which also applies to JSON and XML; `-1`
disables it (unsafe for untrusted input).

`yq` also returns an error when the `for` and splat (`[*]`) expressions in an HCL file loop more than 250,000 times in
total. Set `--max-hcl-loop-iterations` to change the limit; `-1` disables it (unsafe for untrusted input). This only
stops runaway loops: a file with few iterations can still create very large values.

## Expressions and quoting

Tools such as Terraform evaluate HCL expressions. When you edit an HCL file, a string that replaces an expression or
template is written as one too, if it is valid. All other strings are written as quoted text, with `${` and `%{` escaped:
strings from other formats, new attributes, and those that replace text.

- It does not matter where the new value comes from, so values from environment variables and other files can become
  expressions when they replace one. Use `--security-disable-env-ops` and `--security-disable-file-ops` to disable the
  operators that read them. Expressions in other HCL files (e.g. with `eval-all`) stay expressions, and values that are
  quoted in a loaded JSON or YAML file stay text, but text from `load_str` can become an expression.
- Plain text is still quoted: numbers, dates, sums, `true`, `false` and `null`, and words, unless the words replace
  something without a `.` (e.g. `type = string`).
- `--security-allow-unquoted-hcl-expressions` also writes other strings as expressions or templates. Never use it with
  untrusted input.

yq logs a warning (once per run) when it quotes a string that would otherwise be written as an HCL expression, other than
a bare word such as `prod`. Use `-v` to see why each string was quoted or not.

When the result is a single scalar (e.g. `.name`), yq prints its value as it is, without HCL quoting. Do not
append such output to HCL files when the value may be untrusted.

## Blocks and objects

Flow (inline) mappings and mappings inside sequences are written as HCL objects, keeping their key order; a repeated key
keeps its first position and last value. Other mappings are written as blocks, where a chain of single-key mappings
becomes the block's labels.

Mappings of plain data whose keys are not valid HCL identifiers are written as objects with quoted keys rather than
blocks, with a warning. Blocks read from HCL input, and top-level keys, must use valid HCL identifiers.
