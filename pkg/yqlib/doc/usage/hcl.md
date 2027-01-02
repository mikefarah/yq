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

Expressions and templates read from HCL are written back unchanged, unless their value is modified.

When editing HCL (HCL input and output, or `-n`), a string is written as what it replaces:

| Edit | `size = var.small` | `size = "small"` |
|---|---|---|
| `.size = "var.large"` | `size = var.large` | `size = "var.large"` |
| `.size = "${var.a}-b"` | `size = "${var.a}-b"` | `size = "${var.a}-b"` |
| `.size = "hello world"` | `size = "hello world"` | `size = "hello world"` |
| `.size = "large"` | `size = large` | `size = "large"` |

- Use `double_quote` (`dq`) to put quotes around a value, e.g. `.size = dq("large")`.
- A new attribute is an expression if it looks like one, e.g. `var.x` or `lower(var.x)`. Single words, numbers and dates
  are quoted. `example.com` looks like an expression, so use `dq("example.com")`.
- Use `unquote` (`uq`) to write a value without quotes, if it is valid, e.g. to replace text with an expression:
  `.size = uq("var.large")`, or to add a keyword: `.type = uq("string")`.
- They also work in lists, e.g. `.domains += [dq("example.com"), uq("var.b")]`. See
  [quote operators](../operators/quote-operators.md).
- Do not use `.. |= uq` on HCL files. It does this to every value, so text such as `"web"` becomes an expression,
  and escapes are lost. `-P` is ignored for HCL output, with a warning, as it would have the same effect.
- `${...}` is live in quotes, and `$${` gives the plain characters `${`. Take care when changing a value that contains
  `$${`: see the examples below.
- Escaped text that is added to the end of another string, or put in `"\(...)"`, is no longer escaped. Check the result
  when combining values that contain `$${`.
- Values from `strenv`, `env` and `load` work like strings in the expression, so an untrusted one can add code.

When converting other formats to HCL, all strings are quoted, with `${` and `%{` escaped. yq logs a warning (once per
run) when it quotes a string that would otherwise be written as an HCL expression, other than a bare word such as `prod`.

For trusted input, `--security-allow-unquoted-hcl-expressions` also writes plain strings that are valid HCL expressions
unquoted, and double-quoted strings containing `${...}` or `%{...}` as templates. Other strings are still quoted. To
keep a string as text, use single quotes in the YAML, e.g. `zones: ['us-east-1a']`, as an unquoted `us-east-1a` is a
valid HCL expression. Tools such as Terraform evaluate these expressions, so never use it with untrusted input. This can
help when converting HCL to another format and back, but other formats cannot record HCL escapes: an escaped `$${...}` in
the original HCL comes back as a live `${...}` interpolation.

Flow (inline) mappings and mappings inside sequences are written as HCL objects, keeping their key order; a repeated key
keeps its first position and last value. Other mappings are written as blocks, where a chain of single-key mappings
becomes the block's labels.

Mappings of plain data whose keys are not valid HCL identifiers are written as objects with quoted keys rather than
blocks, with a warning. Blocks read from HCL input, and top-level keys, must use valid HCL identifiers.

When the result is a single scalar (e.g. `yq -o=hcl '.name'`), yq prints its value as-is, without HCL quoting. Do not
append such output to HCL files when the value may be untrusted.

## Parse HCL
Given a sample.hcl file of:
```hcl
io_mode = "async"
```
then
```bash
yq -oy sample.hcl
```
will output
```yaml
io_mode: "async"
```

## Roundtrip: Sample Doc
Given a sample.hcl file of:
```hcl
service "cat" {
  process "main" {
    command = ["/usr/local/bin/awesome-app", "server"]
  }

  process "management" {
    command = ["/usr/local/bin/awesome-app", "management"]
  }
}

```
then
```bash
yq sample.hcl
```
will output
```hcl
service "cat" {
  process "main" {
    command = ["/usr/local/bin/awesome-app", "server"]
  }
  process "management" {
    command = ["/usr/local/bin/awesome-app", "management"]
  }
}
```

## Roundtrip: With an update
Given a sample.hcl file of:
```hcl
service "cat" {
  process "main" {
    command = ["/usr/local/bin/awesome-app", "server"]
  }

  process "management" {
    command = ["/usr/local/bin/awesome-app", "management"]
  }
}

```
then
```bash
yq '.service.cat.process.main.command += "meow"' sample.hcl
```
will output
```hcl
service "cat" {
  process "main" {
    command = ["/usr/local/bin/awesome-app", "server", "meow"]
  }
  process "management" {
    command = ["/usr/local/bin/awesome-app", "management"]
  }
}
```

## Editing a value that contains $${
`$${` is plain text and `${` is live. Values you don't change are written back exactly as they were in the file. When you change one, yq has to write it again from the value it read, where both are just `${`. It can't tell which were live, so it makes them all plain text and logs a warning.

Given a sample.hcl file of:
```hcl
name = "$${id}-${var.x}-app"
```
then
```bash
yq '.name |= sub("app"; "web")' sample.hcl
```
will output
```hcl
name = "$${id}-$${var.x}-web"
```

## Choose which parts are live
Write the whole value with `unquote` (`uq`) to have it written exactly as typed.

Given a sample.hcl file of:
```hcl
name = "$${id}-${var.x}-app"
```
then
```bash
yq '.name = uq("$${id}-${var.x}-web")' sample.hcl
```
will output
```hcl
name = "$${id}-${var.x}-web"
```

## Parse HCL: Sample Doc
Given a sample.hcl file of:
```hcl
service "cat" {
  process "main" {
    command = ["/usr/local/bin/awesome-app", "server"]
  }

  process "management" {
    command = ["/usr/local/bin/awesome-app", "management"]
  }
}

```
then
```bash
yq -oy sample.hcl
```
will output
```yaml
service:
  cat:
    process:
      main:
        command:
          - "/usr/local/bin/awesome-app"
          - "server"
      management:
        command:
          - "/usr/local/bin/awesome-app"
          - "management"
```

## Parse HCL: with comments
Given a sample.hcl file of:
```hcl
# Configuration
port = 8080 # server port
```
then
```bash
yq -oy sample.hcl
```
will output
```yaml
# Configuration
port: 8080 # server port
```

## Roundtrip: with comments
Given a sample.hcl file of:
```hcl
# Configuration
port = 8080
```
then
```bash
yq sample.hcl
```
will output
```hcl
# Configuration
port = 8080
```

## Roundtrip: With templates, functions and arithmetic
Given a sample.hcl file of:
```hcl
# Arithmetic with literals and application-provided variables
sum = 1 + addend

# String interpolation and templates
message = "Hello, ${name}!"

# Application-provided functions
shouty_message = upper(message)
```
then
```bash
yq sample.hcl
```
will output
```hcl
# Arithmetic with literals and application-provided variables
sum = 1 + addend
# String interpolation and templates
message = "Hello, ${name}!"
# Application-provided functions
shouty_message = upper(message)
```

## Roundtrip: Separate blocks with same name.
Given a sample.hcl file of:
```hcl
resource "aws_instance" "web" {
  ami = "ami-12345"
}
resource "aws_instance" "db" {
  ami = "ami-67890"
}
```
then
```bash
yq sample.hcl
```
will output
```hcl
resource "aws_instance" "web" {
  ami = "ami-12345"
}
resource "aws_instance" "db" {
  ami = "ami-67890"
}
```

## Encode YAML to HCL
Strings from formats other than HCL are always written as quoted string literals, so they cannot inject HCL expressions, interpolations or blocks. Use `--security-allow-unquoted-hcl-expressions` to write them as raw expressions.

Given a sample.yml file of:
```yaml
name: my-bucket
region: us-east-1
shouty: upper(var.name)
greeting: "Hello, ${var.name}!"
tags:
  env: prod
```
then
```bash
yq -o=hcl sample.yml
```
will output
```hcl
name = "my-bucket"
region = "us-east-1"
shouty = "upper(var.name)"
greeting = "Hello, $${var.name}!"
tags {
  env = "prod"
}
```

## Encode YAML to HCL with unquoted expressions
**UNSAFE** for untrusted input: `--security-allow-unquoted-hcl-expressions` writes plain strings as raw HCL expressions, and double-quoted strings containing `${...}` as templates. Tools such as Terraform will evaluate these. Strings that are not valid HCL expressions are still quoted.

Given a sample.yml file of:
```yaml
shouty: upper(var.name)
greeting: "Hello, ${var.name}!"
literal: 'not an expression'
```
then
```bash
yq -o=hcl --security-allow-unquoted-hcl-expressions sample.yml
```
will output
```hcl
shouty = upper(var.name)
greeting = "Hello, ${var.name}!"
literal = "not an expression"
```

