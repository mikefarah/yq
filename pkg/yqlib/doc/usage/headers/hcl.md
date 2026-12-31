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

Expressions and templates read from HCL input are written back unchanged, unless an operator gives them a different
value. A string typed in the yq expression that replaces one, e.g. `.size = "var.large"`, is written as an expression or
template too, if it is a valid one.

Plain text typed over an expression is still quoted: numbers, dates, sums, `true`, `false` and `null`, and words such as
`us-east-1` or `text/plain`, unless the words replace something without a `.` (e.g. `type = string`). Leave out the yq
quotes to write a number or boolean, e.g. `.size = 5`. Text that looks like a reference, such as `t3.large`, is written
as one, so set its style to keep it as text: `.size = "t3.large" | .size style="double"`.

A template keeps its quotes, so only the `${...}` and `%{...}` in the new string are evaluated: replace `"${var.old}"`
with `"${var.new}"` rather than `"var.new"`.

All other strings are written as quoted string literals, with `${` and `%{` escaped. This includes those from other
formats, environment variables, files, variables and `eval`, values changed by operators such as `sub`, new attributes,
and any that replace quoted text or a number. yq logs a warning (once per run) when it quotes a string that would otherwise be
written as an HCL expression, other than a bare word such as `prod`.

Use `strenv` for untrusted values rather than building the yq expression from them, as yq cannot tell those apart from
what you typed.

For trusted input, `--security-allow-unquoted-hcl-expressions` also writes plain strings that are valid HCL expressions
unquoted, and double-quoted strings containing `${...}` or `%{...}` as templates. Other strings are still quoted. To
keep a string as text, use single quotes in the YAML, e.g. `zones: ['us-east-1a']`, as an unquoted `us-east-1a` is a
valid HCL expression. Tools such as Terraform evaluate these expressions, so never use it with untrusted input. This can
help when converting HCL to another format and back, but other formats cannot record HCL escapes: an escaped `$${...}` in
the original HCL comes back as a live `${...}` interpolation.

When editing HCL with that flag:
- Replacing quoted text keeps its quotes, so clear its style too: `.plain = "var.large" | .plain style=""`.
- It applies to every new plain string in the command, so `.name = "hello"` is written as `name = hello`. Add
  `| .name style="double"` to keep it as text, or make that change separately without the flag.

Flow (inline) mappings and mappings inside sequences are written as HCL objects, keeping their key order; a repeated key
keeps its first position and last value. Other mappings are written as blocks, where a chain of single-key mappings
becomes the block's labels.

Mappings of plain data whose keys are not valid HCL identifiers are written as objects with quoted keys rather than
blocks, with a warning. Blocks read from HCL input, and top-level keys, must use valid HCL identifiers.

When the result is a single scalar (e.g. `yq -o=hcl '.name'`), yq prints its value as-is, without HCL quoting. Do not
append such output to HCL files when the value may be untrusted.
