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

Expressions and templates read from HCL input are written back unchanged, unless their value is modified. All other
strings, including those from other formats, values assigned in the yq expression and modified HCL expressions, are
written as quoted string literals, with `${` and `%{` escaped. yq logs a warning (once per run) when it quotes a string
that would otherwise be written as an HCL expression, other than a bare word such as `prod`.

For trusted input, `--security-allow-unquoted-hcl-expressions` also writes plain strings that are valid HCL expressions
unquoted, and double-quoted strings containing `${...}` or `%{...}` as templates. Other strings are still quoted. Tools
such as Terraform evaluate these expressions, so never use it with untrusted input. This can help when converting HCL to
another format and back, but other formats cannot record HCL escapes: an escaped `$${...}` in the original HCL comes back
as a live `${...}` interpolation.

Operators, conditionals and `for` expressions that only use constants are evaluated, e.g. `1 + 2` is read as `3`.
Decoding fails if this would take too much work, such as creating more than about half a million numbers with nested `for`
expressions. `--max-hcl-evaluation-size` changes the limit, which is shared by all expressions in a file. Numbers with more
than about 1,000 digits are kept as they were written, e.g. `1e5000`. `--max-hcl-evaluation-size=-1` disables both limits, which
is unsafe for untrusted input.

Flow (inline) mappings and mappings inside sequences are written as HCL objects, keeping their key order; a repeated key
keeps its first position and last value. Other mappings are written as blocks, where a chain of single-key mappings
becomes the block's labels.

Mappings of plain data whose keys are not valid HCL identifiers are written as objects with quoted keys rather than
blocks, with a warning. Blocks read from HCL input, and top-level keys, must use valid HCL identifiers.

When the result is a single scalar (e.g. `yq -o=hcl '.name'`), yq prints its value as-is, without HCL quoting. Do not
append such output to HCL files when the value may be untrusted.
