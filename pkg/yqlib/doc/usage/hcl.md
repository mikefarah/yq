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
A string that replaces an expression or template is written as one too.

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

## Edit: change part of an expression or template
To change every item of a list, use `.zones[] |= ...`, as `.zones |= map(...)` makes a new list, which is quoted.

Given a sample.hcl file of:
```hcl
region = var.region
name = "${var.env}-app"
zones = [var.a, var.b]
```
then
```bash
yq '.region |= sub("region", "zone") | .name += "-web" | .zones[] |= sub("var", "local")' sample.hcl
```
will output
```hcl
region = var.zone
name = "${var.env}-app-web"
zones = [local.a, local.b]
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

## Edit: use an environment variable
Here `SIZE` is `var.large`. It is an expression if it replaces one, and text otherwise.

Given a sample.hcl file of:
```hcl
size = var.small
text = "small"
```
then
```bash
SIZE="var.large" yq '(.size, .text, .new) = strenv(SIZE)' sample.hcl
```
will output
```hcl
size = var.large
text = "var.large"
new = "var.large"
```

## Edit: replace an expression with plain text
Words and numbers in yq quotes are written as text. Leave out the yq quotes to write a number or boolean. A word that replaces something without a `.`, such as `uuid()`, is not quoted, so set its style: `.id = "web" | .id style="double"`.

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

## Edit: templates with escapes or directives are quoted
yq cannot change or replace templates that have `$${`, `%{` or unicode escapes, so they become text, with a warning. Edit those by hand, as `--security-allow-unquoted-hcl-expressions` would also evaluate the escaped parts.

Given a sample.hcl file of:
```hcl
escape = "$${id}-${var.env}-app"
directive = "%{ if var.a }app%{ endif }"
```
then
```bash
yq '.[] |= sub("app", "web")' sample.hcl
```
will output
```hcl
escape = "$${id}-$${var.env}-web"
directive = "%%{ if var.a }web%%{ endif }"
```

## Edit: heredocs, split expressions and constants
A heredoc that changes becomes a one-line template. Constant expressions are always written as their value.

Given a sample.hcl file of:
```hcl
doc = <<EOT
Hello ${var.a}
EOT
any = [
  var.a
    || var.b
]
ttl = 60 * 60
```
then
```bash
yq '(.doc, .any[]) |= sub("var.a", "var.c")' sample.hcl
```
will output
```hcl
doc = "Hello ${var.c}\n"
any = [(var.c
    || var.b)]
ttl = 3600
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

