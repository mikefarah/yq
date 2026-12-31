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

## Edit: replace expressions and templates
A string typed in the yq expression is written as the same kind as the expression or template it replaces.

Given a sample.hcl file of:
```hcl
size = var.small
name = "${var.env}-app"
variable "zones" {
  type = string
}
```
then
```bash
yq '.size = "var.large" | .name = "${var.env}-web" | .variable.zones.type = "list(string)"' sample.hcl
```
will output
```hcl
size = var.large
name = "${var.env}-web"
variable "zones" {
  type = list(string)
}
```

## Edit: bulk updates leave other expressions alone
Values that an update does not change are written back as they were.

Given a sample.hcl file of:
```hcl
image = "nginx:1.0"
size = var.small
name = "${var.env}-app"
```
then
```bash
yq '(.. | select(tag == "!!str")) |= sub("nginx:1.0", "nginx:2.0")' sample.hcl
```
will output
```hcl
image = "nginx:2.0"
size = var.small
name = "${var.env}-app"
```

## Edit: change part of an expression or template
Both arguments of `sub` must be typed in the yq expression.

Given a sample.hcl file of:
```hcl
region = var.region
name = "${var.env}-app"
zones = [var.zone_a, "text"]
```
then
```bash
yq '.region |= sub("var", "local") | .name |= sub("app", "web") | .zones |= map(sub("zone", "subnet"))' sample.hcl
```
will output
```hcl
region = local.region
name = "${var.env}-web"
zones = [var.subnet_a, "text"]
```

## Edit: replace an expression with plain text
Words and numbers in yq quotes are written as text. Leave out the yq quotes to write a number or boolean.

Given a sample.hcl file of:
```hcl
region = var.region
version = var.version
count = var.count
```
then
```bash
yq '.region = "us-east-1" | .version = "1.10" | .count = 5' sample.hcl
```
will output
```hcl
region = "us-east-1"
version = "1.10"
count = 5
```

## Edit: replace an expression with text that looks like a reference
Text such as `t3.large`, `app.example.com` or `ghcr.io/foo/bar` cannot be told apart from a reference, so set its style to keep it as text.

Given a sample.hcl file of:
```hcl
web = var.web
db = var.db
```
then
```bash
yq '.web = "t3.large" | .db = "t3.large" | .db style="double"' sample.hcl
```
will output
```hcl
web = t3.large
db = "t3.large"
```

## Edit: replace a template
A template keeps its quotes, so use `${...}` for the parts to evaluate. `$${` is an escape, for a literal `${`.

Given a sample.hcl file of:
```hcl
a = "${var.old}"
b = "${var.old}"
c = "${var.old}"
```
then
```bash
yq '.a = "${var.new}" | .b = "var.new" | .c = "$${id}-${var.new}"' sample.hcl
```
will output
```hcl
a = "${var.new}"
b = "var.new"
c = "$${id}-${var.new}"
```

## Edit: values from elsewhere are quoted
This keeps untrusted values from being evaluated. It includes environment variables, other files, yq variables and `eval`.

Given a sample.hcl file of:
```hcl
size = var.small
name = "${var.env}-app"
```
then
```bash
SIZE="var.large" yq '.size = strenv(SIZE) | .name += "-web"' sample.hcl
```
will output
```hcl
size = "var.large"
name = "$${var.env}-app-web"
```

## Edit: substitutions that are quoted
The result is text if the pattern or replacement comes from elsewhere, or if the template has an escaped `$${`, as that could be evaluated by mistake.

Given a sample.hcl file of:
```hcl
size = var.small
name = "$${id}-${var.env}-app"
```
then
```bash
SIZE="large" yq '.size |= sub("small", strenv(SIZE)) | .name |= sub("app", "web")' sample.hcl
```
will output
```hcl
size = "var.large"
name = "$${id}-$${var.env}-web"
```

## Edit: heredocs, split expressions, comments, directives and constants
A heredoc that changes becomes a one-line template. Expressions with comments, those split over lines without brackets around them, and templates with `%{...}` directives are quoted if they change. Constant expressions are always written as their value.

Given a sample.hcl file of:
```hcl
doc = <<EOT
Hello ${var.a}
EOT
any = [
  var.a
    || var.b
]
call = max(
  var.a,
  var.b
)
note = max(var.a, /* or */ 1)
if = "%{ if var.a }yes%{ endif }"
ttl = 60 * 60
```
then
```bash
yq '(.doc, .any[], .call, .note, .if) |= sub("var.a", "var.c")' sample.hcl
```
will output
```hcl
doc = "Hello ${var.c}\n"
any = ["var.c\n    || var.b"]
call = max(
  var.c,
  var.b
)
note = "max(var.c, /* or */ 1)"
if = "%%{ if var.c }yes%%{ endif }"
ttl = 3600
```

## Edit: map leaves unchanged items alone
Given a sample.hcl file of:
```hcl
zones = [var.zone_a, " text ", "${var.zone_b}"]
```
then
```bash
yq '.zones |= map(trim)' sample.hcl
```
will output
```hcl
zones = [var.zone_a, "text", "${var.zone_b}"]
```

## Edit: new attributes, and replaced text and numbers, are quoted
The next example writes them as expressions.

Given a sample.hcl file of:
```hcl
text = "old"
number = 1
```
then
```bash
yq '.text = "var.text" | .number = "var.number" | .new = "var.new"' sample.hcl
```
will output
```hcl
text = "var.text"
number = "var.number"
new = "var.new"
```

## Edit: add an expression, or replace text with one
**UNSAFE** for untrusted input. Quoted text keeps its quotes unless its style is cleared. The flag applies to every new plain string, so set the style of any that are text.

Given a sample.hcl file of:
```hcl
text = "old"
```
then
```bash
yq --security-allow-unquoted-hcl-expressions '.text = "var.text" | .text style="" | .new = "var.new" | .name = "hello" | .name style="double"' sample.hcl
```
will output
```hcl
text = var.text
new = var.new
name = "hello"
```

## Print a single value
It is printed as it is, without HCL quoting.

Given a sample.hcl file of:
```hcl
name = "${var.env}-app"
```
then
```bash
yq '.name' sample.hcl
```
will output
```hcl
${var.env}-app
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

## Parse HCL: with expressions and templates
Other formats do not record HCL escapes, so `escaped` would come back as a live template with `--security-allow-unquoted-hcl-expressions`.

Given a sample.hcl file of:
```hcl
size = var.small
name = "${var.env}-app"
escaped = "$${var.env}-app"
```
then
```bash
yq -oy sample.hcl
```
will output
```yaml
size: var.small
name: "${var.env}-app"
escaped: "${var.env}-app"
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
**UNSAFE** for untrusted input: plain strings are written as expressions, and double-quoted strings containing `${...}` as templates. Use single quotes in the YAML to keep a string as text. Strings that are not valid HCL expressions are still quoted.

Given a sample.yml file of:
```yaml
shouty: upper(var.name)
greeting: "Hello, ${var.name}!"
literal: 'not an expression'
zones: ['us-east-1a']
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
zones = ["us-east-1a"]
```

## Encode JSON to HCL
Strings are quoted, as they are from YAML.

Given a sample.json file of:
```json
{"size": "var.small", "name": "${var.env}-app"}
```
then
```bash
yq -o=hcl sample.json
```
will output
```hcl
size = "var.small"
name = "$${var.env}-app"
```

## Encode JSON to HCL with unquoted expressions
**UNSAFE** for untrusted input. Expressions are written unquoted, but strings containing `${...}` are still text.

Given a sample.json file of:
```json
{"size": "var.small", "name": "${var.env}-app"}
```
then
```bash
yq -o=hcl --security-allow-unquoted-hcl-expressions sample.json
```
will output
```hcl
size = var.small
name = "$${var.env}-app"
```

## Encode YAML to HCL: keys that are not identifiers
The mapping is written as an object with quoted keys, rather than a block.

Given a sample.yml file of:
```yaml
labels:
  app.kubernetes.io/name: web
  tier: front
```
then
```bash
yq -o=hcl sample.yml
```
will output
```hcl
labels = {
  "app.kubernetes.io/name" = "web"
  tier = "front"
}
```

