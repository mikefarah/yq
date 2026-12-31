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

Tools such as Terraform evaluate HCL expressions, so yq writes strings as quoted text, with `${` and `%{` escaped,
unless it knows that an expression is wanted. The examples below show each case:
- Expressions and templates read from HCL are written back as they were, unless an operator changes their value. This
  includes those from other HCL files (e.g. with `eval-all`), so those files must be trusted too.
- A string typed in the yq expression that replaces an expression or template is written as one too, if it is valid.
  Plain text is still quoted: numbers, dates, sums, `true`, `false` and `null`, and words, unless the words replace
  something without a `.` (e.g. `type = string`).
- The same goes for a change made by `sub`, if its arguments are typed in the yq expression and quoted text in the HCL
  stays text.
- `--security-allow-unquoted-hcl-expressions` also writes other strings as expressions or templates. Never use it with
  untrusted input.

yq logs a warning (once per run) when it quotes a string that would otherwise be written as an HCL expression, other than
a bare word such as `prod`.

Use `strenv` for untrusted values rather than building the yq expression from them, as yq cannot tell those apart from
what you typed.

When the result is a single scalar (e.g. `.name`), yq prints its value as it is, without HCL quoting. Do not
append such output to HCL files when the value may be untrusted.

## Blocks and objects

Flow (inline) mappings and mappings inside sequences are written as HCL objects, keeping their key order; a repeated key
keeps its first position and last value. Other mappings are written as blocks, where a chain of single-key mappings
becomes the block's labels.

Mappings of plain data whose keys are not valid HCL identifiers are written as objects with quoted keys rather than
blocks, with a warning. Blocks read from HCL input, and top-level keys, must use valid HCL identifiers.
