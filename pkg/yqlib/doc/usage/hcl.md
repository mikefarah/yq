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
A valid expression that replaces one is written as one, without quotes. A template keeps its quotes.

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

## Edit: replace an expression with text
`us-east-1`, `1.10` and `2024-01-01` are valid expressions too, so set the style to `double` when you mean text. Anything that is not valid, such as `hello world`, is quoted for you.

Given a sample.hcl file of:
```hcl
a = var.a
b = var.b
c = var.c
d = var.d
```
then
```bash
yq '.a = "us-east-1" | .b = "us-east-1" | .b style="double" | .c = "hello world" | .d = 5' sample.hcl
```
will output
```hcl
a = us-east-1
b = "us-east-1"
c = "hello world"
d = 5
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

## Edit: replaced text is still quoted
Like in HCL, `${...}` is evaluated inside the quotes. Use `$${` for the characters `${`.

Given a sample.hcl file of:
```hcl
size = "small"
name = "app"
note = "text"
```
then
```bash
yq '.size = "var.large" | .name = "${var.env}-app" | .note = "$${literal}"' sample.hcl
```
will output
```hcl
size = "var.large"
name = "${var.env}-app"
note = "$${literal}"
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
A new value is an expression or template if it looks like one. Single words, numbers, dates and sums are text. Names with a `.`, such as `example.com`, look like expressions, so set the style of those that are text.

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
Clear the style of a single word to write it as an expression.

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

## Edit: add keywords with unquoted expressions
The flag does the same for every new word, so set the style of those that are text.

Given a sample.hcl file of:
```hcl
variable "a" {
}
```
then
```bash
yq --security-allow-unquoted-hcl-expressions '.variable.a.type = "string" | .variable.a.default = "web" | .variable.a.default style="double"' sample.hcl
```
will output
```hcl
variable "a" {
  type = string
  default = "web"
}
```

## Edit: put quotes around a value
The `double` style only adds quotes, so `${...}` is still evaluated.

Given a sample.hcl file of:
```hcl
size = var.size
name = var.name
```
then
```bash
yq '.size style="double" | .name = "${var.env}-app" | .name style="double"' sample.hcl
```
will output
```hcl
size = "var.size"
name = "${var.env}-app"
```

## Edit: use an environment variable
These work like strings in the yq command.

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
new = var.large
```

## Edit: load values as text
Loaded values also work like strings in the yq command. This escapes `${` and `%{`, and puts quotes around strings. If you only need to convert a file, `yq -p yaml -o hcl values.yml` already does this.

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
Text from the file is still text, even when it replaces an expression. Clear its style after changing it to make it an expression.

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
This includes text copied or made from it. yq cannot tell which parts of a changed template were escaped, so it escapes them all, with a warning. Edit those by hand. This applies to templates with `$${`, `%{` or unicode escapes.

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

