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

Tools such as Terraform evaluate HCL expressions, so it matters whether a string is written as an expression (`var.size`)
or as text (`"var.size"`).

When you edit HCL, or create it with `-n`:

- A string that replaces an expression is an expression, if it is valid. One that replaces text is quoted.
- A new string is an expression if it looks like one, e.g. `var.size` but not `small`.
- `style="double"` puts quotes around a value, and `style=""` makes a string that you changed or added an expression.
- As in HCL, `${...}` and `%{...}` are evaluated inside quotes. To get the characters `${`, write `$${`. Text that is
  escaped in the file stays escaped.

This is also true of values from `strenv`, `env` and `load`. For example, `.name = strenv(BRANCH)` in a CI job lets
anyone who can name a branch add a `${...}` for Terraform to evaluate, so only use values that you trust. Use
`--security-disable-env-ops` and `--security-disable-file-ops` to turn these operators off.

When you convert another format to HCL, every string is text, whatever its style. Use
`--security-allow-unquoted-hcl-expressions` to write valid expressions and templates without quoting them, but never with
untrusted input.

yq logs a warning (once per run) when it escapes or quotes something that you may have meant as an expression. Use `-v`
to see why each string was quoted or not.

When the result is a single scalar (e.g. `.name`), yq prints its value as it is, without HCL quoting. Do not
append such output to HCL files when the value may be untrusted.

## Blocks and objects

Flow (inline) mappings and mappings inside sequences are written as HCL objects, keeping their key order; a repeated key
keeps its first position and last value. Other mappings are written as blocks, where a chain of single-key mappings
becomes the block's labels.

Mappings of plain data whose keys are not valid HCL identifiers are written as objects with quoted keys rather than
blocks, with a warning. Blocks read from HCL input, and top-level keys, must use valid HCL identifiers.
