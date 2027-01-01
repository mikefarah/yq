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

When you edit HCL, or create it with `-n`, you know whether you mean an expression or text, so yq writes what you say.
When yq converts a file it can't tell, as `example.com` and `"${HOME}"` are both valid HCL, so strings are text by default.
This keeps ordinary values intact, and stops untrusted files from adding code for tools such as Terraform to run.

Editing a file with `region = var.region`, `plain = "small"` and `tags = { Env = var.env }`:

| Edit | Result |
|---|---|
| `.region = "var.other"` | `region = var.other` |
| `.region = "us-east-1"` | `region = us-east-1` |
| `.tags.Env = "prod"`, then `.tags.Env style="double"` | `tags = { Env = "prod" }` |
| `.plain = "var.size"` | `plain = "var.size"` |
| `.plain = "${var.size}-a"` | `plain = "${var.size}-a"` |
| `.new = "var.size"` | `new = var.size` |
| `.new = "small"` | `new = "small"` |

Values in lists and objects follow the same rules, so `.tags.Env = "prod"` alone gives `Env = prod`.
`style="double"` adds quotes, `style=""` removes them from a string you changed, and `$${` gives a literal `${`.

| Converting YAML | Default | With `--security-allow-unquoted-hcl-expressions` |
|---|---|---|
| `var.size` | `"var.size"` | `var.size` |
| `example.com` | `"example.com"` | `example.com` |
| `"${var.size}-a"` | `"$${var.size}-a"` | `"${var.size}-a"` |

Never use the flag with untrusted input. yq logs a warning (once per run) when it quotes or escapes what may be an
expression. Use `-v` to see why.

Values from `strenv`, `env` and `load` work like strings you type, so an untrusted one can add code when you edit. Turn
these operators off with `--security-disable-env-ops` and `--security-disable-file-ops`, or
[load values as text](#edit-load-values-as-text).

When the result is a single scalar (e.g. `.name`), yq prints its value as it is, without HCL quoting. Do not
append such output to HCL files when the value may be untrusted.

## Blocks and objects

Flow (inline) mappings and mappings inside sequences are written as HCL objects, keeping their key order; a repeated key
keeps its first position and last value. Other mappings are written as blocks, where a chain of single-key mappings
becomes the block's labels.

Mappings of plain data whose keys are not valid HCL identifiers are written as objects with quoted keys rather than
blocks, with a warning. Blocks read from HCL input, and top-level keys, must use valid HCL identifiers.
