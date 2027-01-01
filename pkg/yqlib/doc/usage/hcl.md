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

## Edit: change part of an expression or template
Given a sample.hcl file of:
```hcl
region = var.region
name = "${var.env}-app"
files = [var.main, "main.tf"]
```
then
```bash
yq '.region |= sub("region", "zone") | .name += "-web" | .files |= map(sub("main", "test"))' sample.hcl
```
will output
```hcl
region = var.zone
name = "${var.env}-app-web"
files = [var.test, "test.tf"]
```

## Edit: wrap an expression in a function
Given a sample.hcl file of:
```hcl
name = var.name
```
then
```bash
yq '.name |= "lower(\(.))"' sample.hcl
```
will output
```hcl
name = lower(var.name)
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

## Edit: replace text with an expression
Clear the style of text that you changed to write it as an expression. Clearing the style of text that you did not change does nothing.

Given a sample.hcl file of:
```hcl
size = "small"
keep = "var.keep"
```
then
```bash
yq '.size = "var.large" | ... style=""' sample.hcl
```
will output
```hcl
size = var.large
keep = "var.keep"
```

## Edit: add attributes
A new value is an expression or template if it looks like one. Single words, numbers, dates and sums are text. Names with a `.`, such as `example.com`, look like expressions, so set the style of those that are text. Anything that is not valid HCL, such as `hello world`, is always quoted.

Given a sample.hcl file of:
```hcl
name = "app"
```
then
```bash
yq '.size = "var.size" | .tag = "${var.env}-app" | .region = "us-east-1" | .version = "1.10" | .host = "example.com" | .host style="double"' sample.hcl
```
will output
```hcl
name = "app"
size = var.size
tag = "${var.env}-app"
region = "us-east-1"
version = "1.10"
host = "example.com"
```

## Edit: add a keyword
Clear the style of a single word to write it as an expression. `--security-allow-unquoted-hcl-expressions` does this for every new word.

Given a sample.hcl file of:
```hcl
variable "a" {
}
```
then
```bash
yq '.variable.a.type = "string" | .variable.a.type style=""' sample.hcl
```
will output
```hcl
variable "a" {
  type = string
}
```

## Edit: load values as text
Loaded values also work like strings in the yq command. The expression below escapes `${` and `%{`, and puts quotes around strings. If you only need to convert a file, `yq -p yaml -o hcl values.yml` already does this.

Given a sample.hcl file of:
```hcl
size = var.size
name = "web"
```
and a values.yml file of:
```yaml
size: var.large
name: ${var.name}-app
data: file(1)
count: 5
```
then
```bash
yq '. *= (load("values.yml") | (.. | select(tag == "!!str")) |= sub("([$%]){", "$1$1{") | .. style="double")' sample.hcl
```
will output
```hcl
size = "var.large"
name = "$${var.name}-app"
data = "file(1)"
count = 5
```

## Edit: build an expression from text
A string that starts in the yq command works like any other string in it.

Given a sample.hcl file of:
```hcl
region = var.region
zone = var.zone
id = "web"
```
then
```bash
yq '.region = "var." + .id | .zone = "var.\(.id)" | .new = "var." + .id' sample.hcl
```
will output
```hcl
region = var.web
zone = var.web
id = "web"
new = var.web
```

## Edit: copy or add to text
Text that you copy from the file, or add to, is still text, even when it replaces an expression. To make a changed value an expression, clear its style.

Given a sample.hcl file of:
```hcl
size = var.size
name = var.name
other = var.other
id = "web"
```
then
```bash
yq '.size = .id | .name = .id + ".name" | .other = .id + ".name" | .other style=""' sample.hcl
```
will output
```hcl
size = "web"
name = "web.name"
other = web.name
id = "web"
```

## Edit: escaped text stays escaped
Text that is copied or made from escaped text is escaped too. When a template with `$${`, `%{` or unicode escapes changes, yq cannot tell which parts were escaped, so it escapes them all, with a warning. Edit such templates by hand.

Given a sample.hcl file of:
```hcl
note = "$${id}-app"
mixed = "$${id}-${var.env}-app"
```
then
```bash
yq '(.note, .mixed) |= sub("app", "web") | .copy = .note + "-1"' sample.hcl
```
will output
```hcl
note = "$${id}-web"
mixed = "$${id}-$${var.env}-web"
copy = "$${id}-web-1"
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

## Print a single value
A single value is printed as it is, without HCL quoting.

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

