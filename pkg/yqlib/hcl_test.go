//go:build !yq_nohcl

package yqlib

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/mikefarah/yq/v4/test"
	"github.com/zclconf/go-cty/cty"
)

var nestedExample = `service "http" "web_proxy" {
  listen_addr = "127.0.0.1:8080"
}`

var nestedExampleYaml = "service:\n  http:\n    web_proxy:\n      listen_addr: \"127.0.0.1:8080\"\n"

var multipleBlockLabelKeys = `service "cat" {
  process "main" {
    command = ["/usr/local/bin/awesome-app", "server"]
  }

  process "management" {
    command = ["/usr/local/bin/awesome-app", "management"]
  }
}
`
var multipleBlockLabelKeysExpected = `service "cat" {
  process "main" {
    command = ["/usr/local/bin/awesome-app", "server"]
  }
  process "management" {
    command = ["/usr/local/bin/awesome-app", "management"]
  }
}
`

var multipleBlockLabelKeysExpectedUpdate = `service "cat" {
  process "main" {
    command = ["/usr/local/bin/awesome-app", "server", "meow"]
  }
  process "management" {
    command = ["/usr/local/bin/awesome-app", "management"]
  }
}
`

var multipleBlockLabelKeysExpectedYaml = `service:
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
`

var simpleSample = `# Arithmetic with literals and application-provided variables
sum = 1 + addend

# String interpolation and templates
message = "Hello, ${name}!"

# Application-provided functions
shouty_message = upper(message)`

var simpleSampleExpected = `# Arithmetic with literals and application-provided variables
sum = 1 + addend
# String interpolation and templates
message = "Hello, ${name}!"
# Application-provided functions
shouty_message = upper(message)
`

var simpleSampleExpectedYaml = `# Arithmetic with literals and application-provided variables
sum: 1 + addend
# String interpolation and templates
message: "Hello, ${name}!"
# Application-provided functions
shouty_message: upper(message)
`

const loadHclValuesAsText = `load("values.yml") | (.. | select(tag == "!!str")) |= sub("([$%]){", "$1$1{") | .. style="double"`

var hclFormatScenarios = []formatScenario{
	{
		description:  "Parse HCL",
		input:        `io_mode = "async"`,
		expected:     "io_mode: \"async\"\n",
		scenarioType: "decode",
	},
	{
		description:  "Simple decode, no quotes",
		skipDoc:      true,
		input:        `io_mode = async`,
		expected:     "io_mode: async\n",
		scenarioType: "decode",
	},
	{
		description:  "Simple roundtrip, no quotes",
		skipDoc:      true,
		input:        `io_mode = async`,
		expected:     "io_mode = async\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Nested decode",
		skipDoc:      true,
		input:        nestedExample,
		expected:     nestedExampleYaml,
		scenarioType: "decode",
	},
	{
		description:  "Template decode",
		skipDoc:      true,
		input:        `message = "Hello, ${name}!"`,
		expected:     "message: \"Hello, ${name}!\"\n",
		scenarioType: "decode",
	},
	{
		description:  "Roundtrip: with template",
		skipDoc:      true,
		input:        `message = "Hello, ${name}!"`,
		expected:     "message = \"Hello, ${name}!\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: with function",
		skipDoc:      true,
		input:        `shouty_message = upper(message)`,
		expected:     "shouty_message = upper(message)\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: with arithmetic",
		skipDoc:      true,
		input:        `sum = 1 + addend`,
		expected:     "sum = 1 + addend\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Arithmetic decode",
		skipDoc:      true,
		input:        `sum = 1 + addend`,
		expected:     "sum: 1 + addend\n",
		scenarioType: "decode",
	},
	{
		description:  "number attribute",
		skipDoc:      true,
		input:        `port = 8080`,
		expected:     "port: 8080\n",
		scenarioType: "decode",
	},
	{
		description:  "float attribute",
		skipDoc:      true,
		input:        `pi = 3.14`,
		expected:     "pi: 3.14\n",
		scenarioType: "decode",
	},
	{
		description:  "boolean attribute",
		skipDoc:      true,
		input:        `enabled = true`,
		expected:     "enabled: true\n",
		scenarioType: "decode",
	},
	{
		description:  "object/map attribute",
		skipDoc:      true,
		input:        `obj = { a = 1, b = "two" }`,
		expected:     "obj: {a: 1, b: \"two\"}\n",
		scenarioType: "decode",
	},
	{
		description:  "object with integer keys",
		skipDoc:      true,
		input:        `obj = { 1 = "one", 2 = "two" }`,
		expected:     "obj: {1: \"one\", 2: \"two\"}\n",
		scenarioType: "decode",
	},
	{
		description:  "object with boolean keys",
		skipDoc:      true,
		input:        `obj = { (true) = "yes", (false) = "no" }`,
		expected:     "obj: {true: \"yes\", false: \"no\"}\n",
		scenarioType: "decode",
	},
	{
		description:  "object with float keys",
		skipDoc:      true,
		input:        `obj = { (3.14) = "pi" }`,
		expected:     "obj: {3.14: \"pi\"}\n",
		scenarioType: "decode",
	},
	{
		description:  "object with mixed scalar keys",
		skipDoc:      true,
		input:        `obj = { a = 1, 1 = "one", (true) = "yes" }`,
		expected:     "obj: {a: 1, 1: \"one\", true: \"yes\"}\n",
		scenarioType: "decode",
	},
	{
		description:  "nested object with integer keys",
		skipDoc:      true,
		input:        `config = { levels = { 1 = "debug", 2 = "info" } }`,
		expected:     "config: {levels: {1: \"debug\", 2: \"info\"}}\n",
		scenarioType: "decode",
	},
	{
		description:  "nested block",
		skipDoc:      true,
		input:        `server { port = 8080 }`,
		expected:     "server:\n  port: 8080\n",
		scenarioType: "decode",
	},
	{
		description:  "multiple attributes",
		skipDoc:      true,
		input:        "name = \"app\"\nversion = 1\nenabled = true",
		expected:     "name: \"app\"\nversion: 1\nenabled: true\n",
		scenarioType: "decode",
	},
	{
		description:  "binary expression",
		skipDoc:      true,
		input:        `count = 0 - 42`,
		expected:     "count: -42\n",
		scenarioType: "decode",
	},
	{
		description:  "negative number",
		skipDoc:      true,
		input:        `count = -42`,
		expected:     "count: -42\n",
		scenarioType: "decode",
	},
	{
		description:  "scientific notation",
		skipDoc:      true,
		input:        `value = 1e-3`,
		expected:     "value: 0.001\n",
		scenarioType: "decode",
	},
	{
		description:  "nested object",
		skipDoc:      true,
		input:        `config = { db = { host = "localhost", port = 5432 } }`,
		expected:     "config: {db: {host: \"localhost\", port: 5432}}\n",
		scenarioType: "decode",
	},
	{
		description:  "mixed list",
		skipDoc:      true,
		input:        `values = [1, "two", true]`,
		expected:     "values:\n  - 1\n  - \"two\"\n  - true\n",
		scenarioType: "decode",
	},
	{
		description:  "Roundtrip: Sample Doc",
		input:        multipleBlockLabelKeys,
		expected:     multipleBlockLabelKeysExpected,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: With an update",
		input:        multipleBlockLabelKeys,
		expression:   `.service.cat.process.main.command += "meow"`,
		expected:     multipleBlockLabelKeysExpectedUpdate,
		scenarioType: "roundtrip",
	},
	{
		description:    "Edit: replace expressions and templates",
		subdescription: "A valid expression that replaces one is written as one, without quotes. A template keeps its quotes.",
		input:          "size = var.small\nname = \"${var.env}-app\"\nvariable \"zones\" {\n  type = string\n}",
		expression:     `.size = "var.large" | .name = "${var.env}-web" | .variable.zones.type = "list(string)"`,
		expected:       "size = var.large\nname = \"${var.env}-web\"\nvariable \"zones\" {\n  type = list(string)\n}\n",
		scenarioType:   "roundtrip",
		skipDoc:        true,
	},
	{
		description:    "Edit: replace an expression with text",
		subdescription: "`us-east-1`, `1.10` and `2024-01-01` are valid expressions too, so set the style to `double` when you mean text. Anything that is not valid, such as `hello world`, is quoted for you.",
		input:          "a = var.a\nb = var.b\nc = var.c\nd = var.d",
		expression:     `.a = "us-east-1" | .b = "us-east-1" | .b style="double" | .c = "hello world" | .d = 5`,
		expected:       "a = us-east-1\nb = \"us-east-1\"\nc = \"hello world\"\nd = 5\n",
		scenarioType:   "roundtrip",
		skipDoc:        true,
	},
	{
		description:  "Edit: change part of an expression or template",
		input:        "region = var.region\nname = \"${var.env}-app\"\nfiles = [var.main, \"main.tf\"]",
		expression:   `.region |= sub("region", "zone") | .name += "-web" | .files |= map(sub("main", "test"))`,
		expected:     "region = var.zone\nname = \"${var.env}-app-web\"\nfiles = [var.test, \"test.tf\"]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Edit: wrap an expression in a function",
		input:        "name = var.name",
		expression:   `.name |= "lower(\(.))"`,
		expected:     "name = lower(var.name)\n",
		scenarioType: "roundtrip",
	},
	{
		description:    "Edit: bulk updates leave other expressions alone",
		subdescription: "Values that an update does not change are written back as they were.",
		input:          "image = \"nginx:1.0\"\nsize = var.small\nname = \"${var.env}-app\"",
		expression:     `(.. | select(tag == "!!str")) |= sub("nginx:1.0", "nginx:2.0")`,
		expected:       "image = \"nginx:2.0\"\nsize = var.small\nname = \"${var.env}-app\"\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Edit: replaced text is still quoted",
		subdescription: "Like in HCL, `${...}` is evaluated inside the quotes. Use `$${` for the characters `${`.",
		input:          "size = \"small\"\nname = \"app\"\nnote = \"text\"",
		expression:     `.size = "var.large" | .name = "${var.env}-app" | .note = "$${literal}"`,
		expected:       "size = \"var.large\"\nname = \"${var.env}-app\"\nnote = \"$${literal}\"\n",
		scenarioType:   "roundtrip",
		skipDoc:        true,
	},
	{
		description:    "Edit: replace text with an expression",
		subdescription: "Clear the style of text that you changed to write it as an expression. Clearing the style of text that you did not change does nothing.",
		input:          "size = \"small\"\nkeep = \"var.keep\"",
		expression:     `.size = "var.large" | ... style=""`,
		expected:       "size = var.large\nkeep = \"var.keep\"\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Edit: add attributes",
		subdescription: "A new value is an expression or template if it looks like one. Single words, numbers, dates and sums are text. Names with a `.`, such as `example.com`, look like expressions, so set the style of those that are text. Anything that is not valid HCL, such as `hello world`, is always quoted.",
		input:          "name = \"app\"",
		expression:     `.size = "var.size" | .tag = "${var.env}-app" | .region = "us-east-1" | .version = "1.10" | .host = "example.com" | .host style="double"`,
		expected:       "name = \"app\"\nsize = var.size\ntag = \"${var.env}-app\"\nregion = \"us-east-1\"\nversion = \"1.10\"\nhost = \"example.com\"\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Edit: add a keyword",
		subdescription: "Clear the style of a single word to write it as an expression. `--security-allow-unquoted-hcl-expressions` does this for every new word.",
		input:          "variable \"a\" {\n}",
		expression:     `.variable.a.type = "string" | .variable.a.type style=""`,
		expected:       "variable \"a\" {\n  type = string\n}\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Edit: add keywords with unquoted expressions",
		subdescription: "The flag does the same for every new word, so set the style of those that are text.",
		input:          "variable \"a\" {\n}",
		expression:     `.variable.a.type = "string" | .variable.a.default = "web" | .variable.a.default style="double"`,
		expected:       "variable \"a\" {\n  type = string\n  default = \"web\"\n}\n",
		scenarioType:   "roundtrip-unquoted",
		skipDoc:        true,
	},
	{
		description:    "Edit: put quotes around a value",
		subdescription: "The `double` style only adds quotes, so `${...}` is still evaluated.",
		input:          "size = var.size\nname = var.name",
		expression:     `.size style="double" | .name = "${var.env}-app" | .name style="double"`,
		expected:       "size = \"var.size\"\nname = \"${var.env}-app\"\n",
		scenarioType:   "roundtrip",
		skipDoc:        true,
	},
	{
		description:          "Edit: use an environment variable",
		subdescription:       "These work like strings in the yq command.",
		input:                "size = var.small\ntext = \"small\"",
		environmentVariables: map[string]string{"SIZE": "var.large"},
		expression:           `(.size, .text, .new) = strenv(SIZE)`,
		expected:             "size = var.large\ntext = \"var.large\"\nnew = var.large\n",
		scenarioType:         "roundtrip",
		skipDoc:              true,
	},
	{
		description:    "Edit: load values as text",
		subdescription: "Loaded values also work like strings in the yq command. The expression below escapes `${` and `%{`, and puts quotes around strings. If you only need to convert a file, `yq -p yaml -o hcl values.yml` already does this.",
		input:          "size = var.size\nname = \"web\"",
		valuesFile:     "size: var.large\nname: ${var.name}-app\ndata: file(1)\ncount: 5\n",
		expression:     `. *= (` + loadHclValuesAsText + `)`,
		expected:       "size = \"var.large\"\nname = \"$${var.name}-app\"\ndata = \"file(1)\"\ncount = 5\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Edit: build an expression from text",
		subdescription: "A string that starts in the yq command works like any other string in it.",
		input:          "region = var.region\nzone = var.zone\nid = \"web\"",
		expression:     `.region = "var." + .id | .zone = "var.\(.id)" | .new = "var." + .id`,
		expected:       "region = var.web\nzone = var.web\nid = \"web\"\nnew = var.web\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Edit: copy or add to text",
		subdescription: "Text that you copy from the file, or add to, is still text, even when it replaces an expression. To make a changed value an expression, clear its style.",
		input:          "size = var.size\nname = var.name\nother = var.other\nid = \"web\"",
		expression:     `.size = .id | .name = .id + ".name" | .other = .id + ".name" | .other style=""`,
		expected:       "size = \"web\"\nname = \"web.name\"\nother = web.name\nid = \"web\"\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Edit: escaped text stays escaped",
		subdescription: "Text that is copied or made from escaped text is escaped too. When a template with `$${`, `%{` or unicode escapes changes, yq cannot tell which parts were escaped, so it escapes them all, with a warning. Edit such templates by hand.",
		input:          "note = \"$${id}-app\"\nmixed = \"$${id}-${var.env}-app\"",
		expression:     `(.note, .mixed) |= sub("app", "web") | .copy = .note + "-1"`,
		expected:       "note = \"$${id}-web\"\nmixed = \"$${id}-$${var.env}-web\"\ncopy = \"$${id}-web-1\"\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Edit: heredocs, split expressions and constants",
		subdescription: "A heredoc that changes becomes a one-line template. Constant expressions are always written as their value.",
		input:          "doc = <<EOT\nHello ${var.a}\nEOT\nany = [\n  var.a\n    || var.b\n]\nttl = 60 * 60",
		expression:     `(.doc, .any[]) |= sub("var.a", "var.c")`,
		expected:       "doc = \"Hello ${var.c}\\n\"\nany = [(var.c\n    || var.b)]\nttl = 3600\n",
		scenarioType:   "roundtrip",
	},
	{
		description:    "Print a single value",
		subdescription: "A single value is printed as it is, without HCL quoting.",
		input:          "name = \"${var.env}-app\"",
		expression:     `.name`,
		expected:       "${var.env}-app\n",
		scenarioType:   "roundtrip",
	},
	{
		description:  "Parse HCL: Sample Doc",
		input:        multipleBlockLabelKeys,
		expected:     multipleBlockLabelKeysExpectedYaml,
		scenarioType: "decode",
	},
	{
		description:  "block with labels",
		skipDoc:      true,
		input:        `resource "aws_instance" "example" { ami = "ami-12345" }`,
		expected:     "resource:\n  aws_instance:\n    example:\n      ami: \"ami-12345\"\n",
		scenarioType: "decode",
	},
	{
		description:  "block with labels roundtrip",
		skipDoc:      true,
		input:        `resource "aws_instance" "example" { ami = "ami-12345" }`,
		expected:     "resource \"aws_instance\" \"example\" {\n  ami = \"ami-12345\"\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip simple attribute",
		skipDoc:      true,
		input:        `io_mode = "async"`,
		expected:     `io_mode = "async"` + "\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip number attribute",
		skipDoc:      true,
		input:        `port = 8080`,
		expected:     "port = 8080\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip float attribute",
		skipDoc:      true,
		input:        `pi = 3.14`,
		expected:     "pi = 3.14\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip boolean attribute",
		skipDoc:      true,
		input:        `enabled = true`,
		expected:     "enabled = true\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip list of strings",
		skipDoc:      true,
		input:        `tags = ["a", "b"]`,
		expected:     "tags = [\"a\", \"b\"]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip object/map attribute",
		skipDoc:      true,
		input:        `obj = { a = 1, b = "two" }`,
		expected:     "obj = {\n  a = 1\n  b = \"two\"\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip nested block",
		skipDoc:      true,
		input:        `server { port = 8080 }`,
		expected:     "server {\n  port = 8080\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip multiple attributes",
		skipDoc:      true,
		input:        "name = \"app\"\nversion = 1\nenabled = true",
		expected:     "name = \"app\"\nversion = 1\nenabled = true\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Parse HCL: with comments",
		input:        "# Configuration\nport = 8080 # server port",
		expected:     "# Configuration\nport: 8080 # server port\n",
		scenarioType: "decode",
	},
	{
		description:    "Parse HCL: with expressions and templates",
		subdescription: "Other formats do not record HCL escapes, so `escaped` would come back as a live template with `--security-allow-unquoted-hcl-expressions`.",
		input:          "size = var.small\nname = \"${var.env}-app\"\nescaped = \"$${var.env}-app\"",
		expected:       "size: var.small\nname: \"${var.env}-app\"\nescaped: \"${var.env}-app\"\n",
		scenarioType:   "decode",
	},
	{
		description:  "Roundtrip: with comments",
		input:        "# Configuration\nport = 8080",
		expected:     "# Configuration\nport = 8080\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip:  extraction",
		skipDoc:      true,
		input:        simpleSample,
		expression:   ".shouty_message",
		expected:     "upper(message)\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: With templates, functions and arithmetic",
		input:        simpleSample,
		expected:     simpleSampleExpected,
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip example",
		skipDoc:      true,
		input:        simpleSample,
		expected:     simpleSampleExpectedYaml,
		scenarioType: "decode",
	},
	{
		description:  "Parse HCL: List of strings",
		skipDoc:      true,
		input:        `tags = ["a", "b"]`,
		expected:     "tags:\n  - \"a\"\n  - \"b\"\n",
		scenarioType: "decode",
	},
	{
		description:  "roundtrip list of objects",
		skipDoc:      true,
		input:        `items = [{ name = "a", value = 1 }, { name = "b", value = 2 }]`,
		expected:     "items = [{\n  name = \"a\"\n  value = 1\n  }, {\n  name = \"b\"\n  value = 2\n}]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip nested blocks with same name",
		skipDoc:      true,
		input:        "database \"primary\" {\n  host = \"localhost\"\n  port = 5432\n}\ndatabase \"replica\" {\n  host = \"replica.local\"\n  port = 5433\n}",
		expected:     "database \"primary\" {\n  host = \"localhost\"\n  port = 5432\n}\ndatabase \"replica\" {\n  host = \"replica.local\"\n  port = 5433\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip mixed nested structure",
		skipDoc:      true,
		input:        "servers \"web\" {\n  addresses = [\"10.0.1.1\", \"10.0.1.2\"]\n  port = 8080\n}",
		expected:     "servers \"web\" {\n  addresses = [\"10.0.1.1\", \"10.0.1.2\"]\n  port = 8080\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip null value",
		skipDoc:      true,
		input:        `value = null`,
		expected:     "value = null\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip empty list",
		skipDoc:      true,
		input:        `items = []`,
		expected:     "items = []\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip empty object",
		skipDoc:      true,
		input:        `config = {}`,
		expected:     "config = {}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: Separate blocks with same name.",
		input:        "resource \"aws_instance\" \"web\" {\n  ami = \"ami-12345\"\n}\nresource \"aws_instance\" \"db\" {\n  ami = \"ami-67890\"\n}",
		expected:     "resource \"aws_instance\" \"web\" {\n  ami = \"ami-12345\"\n}\nresource \"aws_instance\" \"db\" {\n  ami = \"ami-67890\"\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip deeply nested structure",
		skipDoc:      true,
		input:        "app \"database\" \"primary\" \"connection\" {\n  host = \"db.local\"\n  port = 5432\n}",
		expected:     "app \"database\" \"primary\" \"connection\" {\n  host = \"db.local\"\n  port = 5432\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "roundtrip with leading comments",
		skipDoc:      true,
		input:        "# Main config\nenabled = true\nport = 8080",
		expected:     "# Main config\nenabled = true\nport = 8080\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Multiple attributes with comments (comment safety with safe path separator)",
		skipDoc:      true,
		input:        "# Database config\ndb_host = \"localhost\"\n# Connection pool\ndb_pool = 10",
		expected:     "# Database config\ndb_host = \"localhost\"\n# Connection pool\ndb_pool = 10\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Nested blocks with head comments",
		skipDoc:      true,
		input:        "service \"api\" {\n  # Listen address\n  listen = \"0.0.0.0:8080\"\n  # TLS enabled\n  tls = true\n}",
		expected:     "service \"api\" {\n  # Listen address\n  listen = \"0.0.0.0:8080\"\n  # TLS enabled\n  tls = true\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Multiple blocks with EncodeSeparate preservation",
		skipDoc:      true,
		input:        "resource \"aws_s3_bucket\" \"bucket1\" {\n  bucket = \"my-bucket-1\"\n}\nresource \"aws_s3_bucket\" \"bucket2\" {\n  bucket = \"my-bucket-2\"\n}",
		expected:     "resource \"aws_s3_bucket\" \"bucket1\" {\n  bucket = \"my-bucket-1\"\n}\nresource \"aws_s3_bucket\" \"bucket2\" {\n  bucket = \"my-bucket-2\"\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Blocks with same name handled separately",
		skipDoc:      true,
		input:        "server \"primary\" { port = 8080 }\nserver \"backup\" { port = 8081 }",
		expected:     "server \"primary\" {\n  port = 8080\n}\nserver \"backup\" {\n  port = 8081\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Block label with dot roundtrip (commentPathSep)",
		skipDoc:      true,
		input:        "service \"api.service\" {\n  port = 8080\n}",
		expected:     "service \"api.service\" {\n  port = 8080\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Nested template expression",
		skipDoc:      true,
		input:        `message = "User: ${username}, Role: ${user_role}"`,
		expected:     "message = \"User: ${username}, Role: ${user_role}\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Empty object roundtrip",
		skipDoc:      true,
		input:        `obj = {}`,
		expected:     "obj = {}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Null value in block",
		skipDoc:      true,
		input:        `service { optional_field = null }`,
		expected:     "service {\n  optional_field = null\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "object with integer key and empty value",
		skipDoc:      true,
		input:        `intdict = { 1 = {} }`,
		expected:     "intdict: {1: {}}\n",
		scenarioType: "decode",
	},
	{
		description:  "Roundtrip: expressions that are not simple calls or traversals",
		skipDoc:      true,
		input:        "a = var.list[0]\nb = x ? \"y\" : \"z\"\nc = \"${lookup(m, \"}\")}-s\"",
		expected:     "a = var.list[0]\nb = x ? \"y\" : \"z\"\nc = \"${lookup(m, \"}\")}-s\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: copied expressions stay unquoted",
		skipDoc:      true,
		input:        simpleSample,
		expression:   `.copy = .shouty_message | .greeting = .message`,
		expected:     simpleSampleExpected + "copy = upper(message)\ngreeting = \"Hello, ${name}!\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "A copied expression also keeps its style in YAML",
		skipDoc:      true,
		input:        "a = \"x-${v}\"\nb = foo.bar",
		expression:   `.a = .b`,
		expected:     "a: foo.bar\nb: foo.bar\n",
		scenarioType: "decode",
	},
	{
		description:  "Roundtrip: a string replacing an expression is written as one, but a new attribute is quoted",
		skipDoc:      true,
		input:        simpleSample,
		expression:   `.shouty_message = "upper(other)" | .extra = "hello world"`,
		expected:     "# Arithmetic with literals and application-provided variables\nsum = 1 + addend\n# String interpolation and templates\nmessage = \"Hello, ${name}!\"\n# Application-provided functions\nshouty_message = upper(other)\nextra = \"hello world\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: escaped template sequences stay escaped",
		skipDoc:      true,
		input:        `literal = "$${not_interpolated} %%{not_a_directive}"`,
		expected:     "literal = \"$${not_interpolated} %%{not_a_directive}\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: replaced text stays quoted and new text does not with unquoted expressions",
		skipDoc:      true,
		input:        "plain = \"text\"",
		expression:   `.plain = "var.large" | .name = "hello"`,
		expected:     "plain = \"var.large\"\nname = hello\n",
		scenarioType: "roundtrip-unquoted",
	},
	{
		description:    "Encode YAML to HCL",
		subdescription: "Strings from formats other than HCL are always written as quoted string literals, so they cannot inject HCL expressions, interpolations or blocks. Use `--security-allow-unquoted-hcl-expressions` to write them as raw expressions.",
		input:          "name: my-bucket\nregion: us-east-1\nshouty: upper(var.name)\ngreeting: \"Hello, ${var.name}!\"\ntags:\n  env: prod\n",
		expected:       "name = \"my-bucket\"\nregion = \"us-east-1\"\nshouty = \"upper(var.name)\"\ngreeting = \"Hello, $${var.name}!\"\ntags {\n  env = \"prod\"\n}\n",
		scenarioType:   "encode",
	},
	{
		description:    "Encode YAML to HCL with unquoted expressions",
		subdescription: "**UNSAFE** for untrusted input: plain strings are written as expressions, and double-quoted strings containing `${...}` as templates. Use single quotes in the YAML to keep a string as text. Strings that are not valid HCL expressions are still quoted.",
		input:          "shouty: upper(var.name)\ngreeting: \"Hello, ${var.name}!\"\nliteral: 'not an expression'\nzones: ['us-east-1a']\n",
		expected:       "shouty = upper(var.name)\ngreeting = \"Hello, ${var.name}!\"\nliteral = \"not an expression\"\nzones = [\"us-east-1a\"]\n",
		scenarioType:   "encode-unquoted",
	},
	{
		description:    "Encode JSON to HCL",
		subdescription: "Strings are quoted, as they are from YAML.",
		input:          "{\"size\": \"var.small\", \"name\": \"${var.env}-app\"}\n",
		expected:       "size = \"var.small\"\nname = \"$${var.env}-app\"\n",
		scenarioType:   "encode-json",
	},
	{
		description:    "Encode JSON to HCL with unquoted expressions",
		subdescription: "**UNSAFE** for untrusted input. Expressions are written unquoted, but strings containing `${...}` are still text.",
		input:          "{\"size\": \"var.small\", \"name\": \"${var.env}-app\"}\n",
		expected:       "size = var.small\nname = \"$${var.env}-app\"\n",
		scenarioType:   "encode-json-unquoted",
	},
	{
		description:    "Encode YAML to HCL: keys that are not identifiers",
		subdescription: "The mapping is written as an object with quoted keys, rather than a block.",
		input:          "labels:\n  app.kubernetes.io/name: web\n  tier: front\n",
		expected:       "labels = {\n  \"app.kubernetes.io/name\" = \"web\"\n  tier = \"front\"\n}\n",
		scenarioType:   "encode",
	},
	{
		description:  "Roundtrip: quoted for as the first object key stays quoted",
		skipDoc:      true,
		input:        "o = {\n  \"for\" = 1\n  b = var.x\n}\n",
		expected:     "o = {\n  \"for\" = 1\n  b = var.x\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "HCL roundtrip via YAML needs unquoted expressions",
		skipDoc:      true,
		input:        "sum: 1 + addend\nmessage: \"Hello, ${name}!\"\nshouty_message: upper(message)\n",
		expected:     "sum = 1 + addend\nmessage = \"Hello, ${name}!\"\nshouty_message = upper(message)\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:  "HCL via YAML is quoted by default",
		skipDoc:      true,
		input:        "sum: 1 + addend\nmessage: \"Hello, ${name}!\"\nshouty_message: upper(message)\n",
		expected:     "sum = \"1 + addend\"\nmessage = \"Hello, $${name}!\"\nshouty_message = \"upper(message)\"\n",
		scenarioType: "encode",
	},
	{
		description:  "JSON strings are quoted",
		skipDoc:      true,
		input:        `{"a": "file(var.secret)", "url": "https://example.com/path", "name": "my-bucket", "t": "${var.x}"}`,
		expected:     "a = \"file(var.secret)\"\nurl = \"https://example.com/path\"\nname = \"my-bucket\"\nt = \"$${var.x}\"\n",
		scenarioType: "encode-json",
	},
	{
		description:   "JSON key cannot inject blocks",
		skipDoc:       true,
		input:         `{"app = \"a\"\nresource \"null_resource\" \"marker_block\" {\n}\n#": "val"}`,
		expectedError: `cannot encode "app = \"a\"\nresource \"null_resource\" \"marker_block\" {\n}\n#" as an HCL attribute name or block type: it is not a valid HCL identifier`,
		scenarioType:  "encode-json",
	},
	{
		description:  "Unicode identifiers are valid",
		skipDoc:      true,
		input:        "café: 1\nnaïve:\n  größe: 2\n",
		expected:     "café = 1\nnaïve {\n  größe = 2\n}\n",
		scenarioType: "encode",
	},
	{
		description:  "Block labels are escaped",
		skipDoc:      true,
		input:        "resource:\n  aws_s3_bucket:\n    \"b\\\" {}\\ninjected\":\n      bucket: my-bucket\n",
		expected:     "resource \"aws_s3_bucket\" \"b\\\" {}\\ninjected\" {\n  bucket = \"my-bucket\"\n}\n",
		scenarioType: "encode",
	},
	{
		description:  "Double quoted string cannot break out of template",
		skipDoc:      true,
		input:        `msg: "hello\"\ninjected_attr = \"extra\"\nother = \"${var.name}"` + "\n",
		expected:     `msg = "hello\"\ninjected_attr = \"extra\"\nother = \"$${var.name}"` + "\n",
		scenarioType: "encode",
	},
	{
		description:  "Double quoted string cannot break out of template with unquoted expressions",
		skipDoc:      true,
		input:        `msg: "hello\"\ninjected_attr = \"extra\"\n%{ if true }\tother = \"${var.name}"` + "\n",
		expected:     `msg = "hello\"\ninjected_attr = \"extra\"\n%%{ if true }\tother = \"$${var.name}"` + "\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:  "Unclosed interpolation is quoted",
		skipDoc:      true,
		input:        "a: \"${\"\nb: \"prefix ${\"\nc: \"prefix ${unclosed\"\n",
		expected:     "a = \"$${\"\nb = \"prefix $${\"\nc = \"prefix $${unclosed\"\n",
		scenarioType: "encode",
	},
	{
		description:  "Multiline properties comment",
		skipDoc:      true,
		input:        "# header line\n# injected_attr = \"extra\"\napp_name = demo\n",
		expected:     "# header line\n# injected_attr = \"extra\"\napp_name = \"demo\"\n",
		scenarioType: "encode-props",
	},
	{
		description:  "Head comments containing regex replacement references",
		skipDoc:      true,
		input:        "x: 1\n# note $0 ${1} $$\napp_name: \"x\"\n",
		expected:     "x = 1\n# note $0 ${1} $$\napp_name = \"x\"\n",
		scenarioType: "encode",
	},
	{
		description:   "Invalid top level attribute name",
		skipDoc:       true,
		input:         "\"bad key\": 1\n",
		expectedError: `cannot encode "bad key" as an HCL attribute name or block type: it is not a valid HCL identifier`,
		scenarioType:  "encode",
	},
	{
		description:  "Mappings with keys that are not identifiers are written as objects",
		skipDoc:      true,
		input:        "service:\n  \"bad key\": 1\n  ok: 2\n  \"x {}\\ninjected\":\n    a: 1\nmetadata:\n  labels:\n    app.kubernetes.io/name: web\n",
		expected:     "service = {\n  \"bad key\" = 1\n  ok = 2\n  \"x {}\\ninjected\" = {\n    a = 1\n  }\n}\nmetadata {\n  labels = {\n    \"app.kubernetes.io/name\" = \"web\"\n  }\n}\n",
		scenarioType: "encode",
	},
	{
		description:  "Roundtrip: object with quoted keys inside a block",
		skipDoc:      true,
		input:        "r \"a\" {\n  tags = { \"k.io/x\" = 1 }\n}",
		expected:     "r \"a\" {\n  tags = {\n    \"k.io/x\" = 1\n  }\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: modified expressions stay expressions",
		skipDoc:      true,
		input:        "x = foo",
		expression:   `.x += " + file(\"/etc/passwd\")"`,
		expected:     "x = foo + file(\"/etc/passwd\")\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Constants in templates",
		skipDoc:      true,
		input:        `x = "${5}-${true}-${null}-${1.5}-${"s"}"`,
		expected:     "x: \"${5}-${true}-${null}-${1.5}-${\\\"s\\\"}\"\n",
		scenarioType: "decode",
	},
	{
		description:  "Roundtrip: modified templates stay templates",
		skipDoc:      true,
		input:        `x = "a ${b}"`,
		expression:   `.x |= sub("a"; "z")`,
		expected:     "x = \"z ${b}\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: templates, directives and heredocs are preserved",
		skipDoc:      true,
		input:        "a = \"50%${var.u}\"\nb = \"%{ if var.x }yes%{ endif }\"\nc = \"$${lit} ${v}\"\nd = <<EOT\nhi ${n}\nEOT\nblk \"l\" {\n  h = <<-EOT\n    in ${z}\n    EOT\n}",
		expected:     "a = \"50%${var.u}\"\nb = \"%{ if var.x }yes%{ endif }\"\nc = \"$${lit} ${v}\"\nd = <<EOT\nhi ${n}\nEOT\nblk \"l\" {\n  h = <<-EOT\n    in ${z}\n    EOT\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: multi-line expression with comments",
		skipDoc:      true,
		input:        "e = foo(\n  1, # one\n  2,\n)",
		expected:     "e = foo(\n  1, # one\n  2,\n)\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Percent before interpolation with unquoted expressions",
		skipDoc:      true,
		input:        "a: \"50%${var.u}\"\n",
		expected:     "a = \"50%${var.u}\"\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:  "Strings that are not valid expressions are quoted with unquoted expressions",
		skipDoc:      true,
		input:        "a: \"prefix ${\"\nb: \"${\"\nc: \"prefix ${unclosed\"\nd: foo((\ne: |\n  var.x\n  injected = 1\nf: hello world\ng: 1.2.3\nh: \"$${x}\"\nok: upper(x)\n",
		expected:     "a = \"prefix $${\"\nb = \"$${\"\nc = \"prefix $${unclosed\"\nd = \"foo((\"\ne = \"var.x\\ninjected = 1\\n\"\nf = \"hello world\"\ng = \"1.2.3\"\nh = \"$$${x}\"\nok = upper(x)\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:  "Strings with comments are quoted with unquoted expressions",
		skipDoc:      true,
		input:        "a: foo # yaml comment\nb: \"foo # evil\"\nc: foo // evil\nd: foo /* evil */\n",
		expected:     "a = foo\nb = \"foo # evil\"\nc = \"foo // evil\"\nd = \"foo /* evil */\"\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:   "Invalid key in a block read from HCL",
		skipDoc:       true,
		input:         "resource \"aws_instance\" \"web\" {\n  ami = var.ami\n}",
		expression:    `.resource.aws_instance.web["Name tag"] = "x"`,
		expectedError: `cannot encode "Name tag" as an HCL attribute name or block type: it is not a valid HCL identifier`,
		scenarioType:  "roundtrip",
	},
	{
		description:  "Roundtrip: expressions inside objects and lists",
		skipDoc:      true,
		input:        "resource \"aws_s3_bucket\" \"b\" {\n  tags = { Name = var.name, z = 1, b = \"lit\" }\n}\nl = [var.a, \"lit\", 1, { k = upper(x) }]",
		expected:     "l = [var.a, \"lit\", 1, {\n  k = upper(x)\n}]\nresource \"aws_s3_bucket\" \"b\" {\n  tags = {\n    Name = var.name\n    z = 1\n    b = \"lit\"\n  }\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: quoted styles quote expressions",
		skipDoc:      true,
		input:        "x = foo\ny = upper(a)\nz = \"hi ${n}\"",
		expression:   `.x style="double" | .y style="single" | .z style="single"`,
		expected:     "x = \"foo\"\ny = \"upper(a)\"\nz = \"hi ${n}\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: clearing styles keeps the meaning of templates, expressions and strings",
		skipDoc:      true,
		input:        "name = \"${var.env}-app\"\nsize = var.size\nwrap = \"${var.x}\"\nnum = \"n${1}\"\ndir = \"%{ if var.x }yes%{ endif }\"\nstr = \"var.a\"\nlit = \"$${var.x}\"\nmix = \"a$${b}${var.c}%%{d}\"\nl = [\"${var.c}\", var.d, \"$${e}\", [\"x-${f}\"]]\nh = <<EOT\n{\"a\": \"${var.a}\"}\n$${lit}\nEOT\nblk \"c\" {\n  z = \"${var.z}s\"\n  tags = { Name = \"web-${var.env}\", s = \"var.b\" }\n}",
		expression:   `... style=""`,
		expected:     "name = \"${var.env}-app\"\nsize = var.size\nwrap = \"${var.x}\"\nnum = \"n${1}\"\ndir = \"%{ if var.x }yes%{ endif }\"\nstr = \"var.a\"\nlit = \"$${var.x}\"\nmix = \"a$${b}${var.c}%%{d}\"\nl = [\"${var.c}\", var.d, \"$${e}\", [\"x-${f}\"]]\nh = <<EOT\n{\"a\": \"${var.a}\"}\n$${lit}\nEOT\nblk \"c\" {\n  z = \"${var.z}s\"\n  tags {\n    Name = \"web-${var.env}\"\n    s = \"var.b\"\n  }\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: pretty printing keeps the meaning of templates, expressions and strings",
		skipDoc:      true,
		input:        "name = \"${var.env}-app\"\nsize = var.size\nwrap = \"${var.x}\"\nnum = \"n${1}\"\ndir = \"%{ if var.x }yes%{ endif }\"\nstr = \"var.a\"\nlit = \"$${var.x}\"\nmix = \"a$${b}${var.c}%%{d}\"\nl = [\"${var.c}\", var.d, \"$${e}\", [\"x-${f}\"]]\nh = <<EOT\n{\"a\": \"${var.a}\"}\n$${lit}\nEOT\nblk \"c\" {\n  z = \"${var.z}s\"\n  tags = { Name = \"web-${var.env}\", s = \"var.b\" }\n}",
		expression:   PrettyPrintExp,
		expected:     "name = \"${var.env}-app\"\nsize = var.size\nwrap = \"${var.x}\"\nnum = \"n${1}\"\ndir = \"%{ if var.x }yes%{ endif }\"\nstr = \"var.a\"\nlit = \"$${var.x}\"\nmix = \"a$${b}${var.c}%%{d}\"\nl = [\"${var.c}\", var.d, \"$${e}\", [\"x-${f}\"]]\nh = <<EOT\n{\"a\": \"${var.a}\"}\n$${lit}\nEOT\nblk \"c\" {\n  z = \"${var.z}s\"\n  tags {\n    Name = \"web-${var.env}\"\n    s = \"var.b\"\n  }\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: clearing styles with unquoted expressions keeps templates and unquotes strings",
		skipDoc:      true,
		input:        "name = \"${var.env}-app\"\nsize = var.size\nwrap = \"${var.x}\"\nnum = \"n${1}\"\ndir = \"%{ if var.x }yes%{ endif }\"\nstr = \"var.a\"\nlit = \"$${var.x}\"\nmix = \"a$${b}${var.c}%%{d}\"\nl = [\"${var.c}\", var.d, \"$${e}\", [\"x-${f}\"]]\nh = <<EOT\n{\"a\": \"${var.a}\"}\n$${lit}\nEOT\nblk \"c\" {\n  z = \"${var.z}s\"\n  tags = { Name = \"web-${var.env}\", s = \"var.b\" }\n}",
		expression:   `... style=""`,
		expected:     "name = \"${var.env}-app\"\nsize = var.size\nwrap = \"${var.x}\"\nnum = \"n${1}\"\ndir = \"%{ if var.x }yes%{ endif }\"\nstr = var.a\nlit = \"$${var.x}\"\nmix = \"a$${b}${var.c}%%{d}\"\nl = [\"${var.c}\", var.d, \"$${e}\", [\"x-${f}\"]]\nh = <<EOT\n{\"a\": \"${var.a}\"}\n$${lit}\nEOT\nblk \"c\" {\n  z = \"${var.z}s\"\n  tags {\n    Name = \"web-${var.env}\"\n    s = var.b\n  }\n}\n",
		scenarioType: "roundtrip-unquoted",
	},
	{
		description:  "Roundtrip: clearing styles makes changed text an expression",
		skipDoc:      true,
		input:        "a = \"x-${b}\"\nc = d\ne = [\"${f}\"]\ng = \"$${h}\"\ni = \"var.i\"",
		expression:   `.a |= sub("x"; "y") | .c += "(x)" | .e[0] = "${z}" | .g = "${g}" | .i = "var.j" | ... style=""`,
		expected:     "a = \"y-${b}\"\nc = d(x)\ne = [\"${z}\"]\ng = \"${g}\"\ni = var.j\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: heredocs without interpolation keep their form when styles are cleared",
		skipDoc:      true,
		input:        "a = <<EOT\nvar.a\nEOT\nb = [<<EOT\nhi\nEOT\n, 1]",
		expression:   `... style=""`,
		expected:     "a = <<EOT\nvar.a\nEOT\nb = [<<EOT\nhi\nEOT\n, 1]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Strings inside objects and lists are quoted",
		skipDoc:      true,
		input:        "a:\n  - file(var.secret)\n  - {k: upper(x), \"bad key\": \"${y}\"}\n",
		expected:     "a = [\"file(var.secret)\", {\n  k = \"upper(x)\"\n  \"bad key\" = \"$${y}\"\n}]\n",
		scenarioType: "encode",
	},
	{
		description:  "Roundtrip: escaped literals stay escaped with unquoted expressions",
		skipDoc:      true,
		input:        "a = \"$${x}\"\nb = \"50%%{x}\"\nc = \"x${y}\"\nd = [\"$${z}\"]",
		expected:     "a = \"$${x}\"\nb = \"50%%{x}\"\nc = \"x${y}\"\nd = [\"$${z}\"]\n",
		scenarioType: "roundtrip-unquoted",
	},
	{
		description:  "Unclosed interpolations and directives with unquoted expressions",
		skipDoc:      true,
		input:        "a: \"x ${\"\nb: \"${a} ${\"\nc: \"%{ if x }${y}\"\n",
		expected:     "a = \"x $${\"\nb = \"$${a} $${\"\nc = \"%%{ if x }$${y}\"\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:  "Template directives with unquoted expressions",
		skipDoc:      true,
		input:        "a: \"%{ for x in xs }${x}%{ endfor }!\"\nb: \"%{ if c }yes%{ endif }\"\n",
		expected:     "a = \"%{ for x in xs }${x}%{ endfor }!\"\nb = \"%{ if c }yes%{ endif }\"\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:  "Roundtrip: expression copied onto a quoted string",
		skipDoc:      true,
		input:        "message = \"Hello, ${name}!\"\nlit = \"plain\"\nshouty = upper(message)",
		expression:   `.message = .shouty | .lit = .message`,
		expected:     "message = upper(message)\nlit = upper(message)\nshouty = upper(message)\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: multi-line comments in blocks keep their indentation",
		skipDoc:      true,
		input:        "blk {\n  # one\n  # two $1\n  a = 1\n}",
		expected:     "blk {\n  # one\n  # two $1\n  a = 1\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: comments stay with their own attribute when blocks share attribute names",
		skipDoc:      true,
		input:        "variable \"a\" {\n  # type of a\n  type = string\n  # default of a\n  default = \"x\"\n}\nvariable \"b\" {\n  # type of b\n  type = number\n  default = 1\n}\nvariable \"c\" {\n  type = bool\n}\n",
		expected:     "variable \"a\" {\n  # type of a\n  type = string\n  # default of a\n  default = \"x\"\n}\nvariable \"b\" {\n  # type of b\n  type = number\n  default = 1\n}\nvariable \"c\" {\n  type = bool\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: comments are not copied into lists, objects or function calls",
		skipDoc:      true,
		input:        "# top\nx = 1\n# the name\nname = \"a\"\nlist = [{ name = \"b\" }]\nobj = { name = \"c\" }\ncall = merge(var.t, {\n  name = \"d\"\n})\n",
		expected:     "# top\nx = 1\n# the name\nname = \"a\"\nlist = [{\n  name = \"b\"\n}]\nobj = {\n  name = \"c\"\n}\ncall = merge(var.t, {\n  name = \"d\"\n})\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Comments on repeated keys at different levels",
		skipDoc:      true,
		input:        "x: 1\n# top\n# of file\nname: a\nblk:\n  # in block\n  # name\n  name: b\n  obj: {\n    # in object\n    name: c}\n",
		expected:     "x = 1\n# top\n# of file\nname = \"a\"\nblk {\n  # in block\n  # name\n  name = \"b\"\n  obj = {\n    # in object\n    name = \"c\"\n  }\n}\n",
		scenarioType: "encode",
	},
	{
		description:  "Comments on repeated properties keys",
		skipDoc:      true,
		input:        "x = 1\n# first type\na.type = one\n# second type\nb.type = two\nc.type = three\n",
		expected:     "x = \"1\"\na {\n  # first type\n  type = \"one\"\n}\nb {\n  # second type\n  type = \"two\"\n}\nc {\n  type = \"three\"\n}\n",
		scenarioType: "encode-props",
	},
	{
		description:  "Comments on block keys are not copied to an attribute with the same name",
		skipDoc:      true,
		input:        "x: 1\n# the server block\nserver:\n  port: 80\nother:\n  server: web\n",
		expected:     "x = 1\nserver {\n  port = 80\n}\nother {\n  server = \"web\"\n}\n",
		scenarioType: "encode",
	},
	{
		description:  "Roundtrip: comments are not copied into expressions split over lines",
		skipDoc:      true,
		input:        "# top\nx = 1\n# doc\nfoo = 1\nl = (var.a ||\n  foo == 2)\nm = [(var.a ||\n  foo == 2)]\n",
		expected:     "# top\nx = 1\n# doc\nfoo = 1\nl = (var.a ||\n  foo == 2)\nm = [(var.a ||\n  foo == 2)]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: comments between heredocs and strings that look like attributes",
		skipDoc:      true,
		input:        "blk {\n  a = <<EOT\nb = 1\nEOT\n  # about b, $1\n  b = \"b    = ${x}\"\n  # about c    = 3\n  c = [1, \"c = 2\"]\n}\n",
		expected:     "blk {\n  a = <<EOT\nb = 1\nEOT\n  # about b, $1\n  b = \"b    = ${x}\"\n  # about c    = 3\n  c = [1, \"c = 2\"]\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: heredocs inside lists and objects",
		skipDoc:      true,
		input:        "c = [<<EOT\nhi\nEOT\n, \"x\"]\no = { k = <<EOT\nyo\nEOT\n }",
		expected:     "c = [<<EOT\nhi\nEOT\n, \"x\"]\no = {\n  k = <<EOT\nyo\nEOT\n\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Unquoted expressions keep the previous output for expressions and templates",
		skipDoc:      true,
		input:        "env: prod\nd: \"${a}\"\nref: var.x\ncall: upper(var.x)\nsum: 1 + addend\n",
		expected:     "env = prod\nd = \"${a}\"\nref = var.x\ncall = upper(var.x)\nsum = 1 + addend\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:  "Roundtrip: heredocs and strings are not changed by spacing or comments",
		skipDoc:      true,
		input:        "x = <<EOT\nhello    = world\n  foo = 2\nEOT\nfoo = 3\ns = \"a    = b\"",
		expression:   `(.foo | key) head_comment = "c"`,
		expected:     "x = <<EOT\nhello    = world\n  foo = 2\nEOT\n# c\nfoo = 3\ns = \"a    = b\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: expression ending in a heredoc inside a list",
		skipDoc:      true,
		input:        "b = [var.a ? \"x\" : <<EOT\nhi\nEOT\n, 2]",
		expected:     "b = [var.a ? \"x\" : <<EOT\nhi\nEOT\n, 2]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: expression split over lines in a list is put in parentheses",
		skipDoc:      true,
		input:        "a = 1\nl = [\n  var.a\n    ? 1 : 2,\n]",
		expression:   ".a = 2",
		expected:     "a = 2\nl = [(var.a\n    ? 1 : 2)]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: split expression moved out of a list",
		skipDoc:      true,
		input:        "l = [\n  var.a # why\n    || var.b, # trailing\n]",
		expression:   ".b = .l[0]",
		expected:     "l = [(var.a # why\n    || var.b)]\nb = (var.a # why\n    || var.b)\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: split expression ending in a heredoc",
		skipDoc:      true,
		input:        "l = [\n  var.a\n    ? 1 : <<EOT\nhi\nEOT\n  , 2,\n]",
		expected:     "l = [(\nvar.a\n    ? 1 : <<EOT\nhi\nEOT\n), 2]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: expression that is valid over several lines gets no parentheses",
		skipDoc:      true,
		input:        "a = (var.a # why\n  == var.b)\nl = [f(\n  var.a\n  || var.b\n)]",
		expected:     "a = (var.a # why\n  == var.b)\nl = [f(\n  var.a\n  || var.b\n)]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: line starting with == is not joined on to the previous line",
		skipDoc:      true,
		input:        "a = (var.a\n  == var.b)\nb = (<<EOT\nhi\nEOT\n  == var.b)\nc = { k   = 1 }",
		expected:     "a = (var.a\n  == var.b)\nb = (<<EOT\nhi\nEOT\n  == var.b)\nc = {\n  k = 1\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: changed split expression is put in brackets",
		skipDoc:      true,
		input:        "l = [\n  var.a\n    || var.b,\n]",
		expression:   `.l[0] |= sub("var.b"; "var.c")`,
		expected:     "l = [(var.a\n    || var.c)]\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Split strings from other formats are quoted with unquoted expressions",
		skipDoc:      true,
		input:        "l:\n  - |-\n    var.a\n      || var.b\n",
		expected:     "l = [\"var.a\\n  || var.b\"]\n",
		scenarioType: "encode-unquoted",
	},
	{
		description:  "Roundtrip: heredocs inside nested lists and objects",
		skipDoc:      true,
		input:        "a = [[<<EOT\nhi\nEOT\n, [{ k = [<<EOT\nyo\nEOT\n] }, 1]], 2]",
		expected:     "a = [[<<EOT\nhi\nEOT\n  , [{\n    k = [<<EOT\nyo\nEOT\n    ]\n}, 1]], 2]\n",
		scenarioType: "roundtrip",
	},
	{
		description:   "Invalid key in a block of plain values read from HCL",
		skipDoc:       true,
		input:         "locals {\n  a = 1\n}",
		expression:    `.locals["c d"] = 1`,
		expectedError: `cannot encode "c d" as an HCL attribute name or block type: it is not a valid HCL identifier`,
		scenarioType:  "roundtrip",
	},
	{
		description:  "Interpolation only string decode",
		skipDoc:      true,
		input:        `c = "${var.x}"`,
		expected:     "c: \"${var.x}\"\n",
		scenarioType: "decode",
	},
	{
		description:  "Roundtrip: interpolation only string",
		skipDoc:      true,
		input:        `c = "${var.x}"`,
		expected:     "c = \"${var.x}\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: modified interpolation only string stays a template",
		skipDoc:      true,
		input:        `c = "${var.x}"`,
		expression:   `.c |= sub("x"; "y")`,
		expected:     "c = \"${var.y}\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "TOML tables with keys that are not identifiers are written as objects",
		skipDoc:      true,
		input:        "[server]\nname = \"x\"\n\"bad key\" = 1\n",
		expected:     "server = {\n  name = \"x\"\n  \"bad key\" = 1\n}\n",
		scenarioType: "encode-toml",
	},
	{
		description:  "Object keys keep their order",
		skipDoc:      true,
		input:        "flow: {z: 1, a: 2}\nlist: [{z: 1, a: 2}]\n",
		expected:     "flow = {\n  z = 1\n  a = 2\n}\nlist = [{\n  z = 1\n  a = 2\n}]\n",
		scenarioType: "encode",
	},
	{
		description:  "Repeated object keys keep their first position and last value",
		skipDoc:      true,
		input:        `{"a": [{"y": 1, "z": 2, "y": 3}]}`,
		expected:     "a = [{\n  y = 3\n  z = 2\n}]\n",
		scenarioType: "encode-json",
	},
	{
		description:  "Flow mappings are attributes, not block labels",
		skipDoc:      true,
		input:        "a:\n  b: {c: 1}\n",
		expected:     "a {\n  b = {\n    c = 1\n  }\n}\n",
		scenarioType: "encode",
	},
	{
		description:  "Roundtrip: object of values read from HCL with keys that are not identifiers",
		skipDoc:      true,
		input:        "name = \"web\"\nblk {\n}",
		expression:   `.labels = {"app.io/name": .name, "ref": .name} | .blk.tags = {"k.io/a": "v"}`,
		expected:     "name = \"web\"\nblk {\n  tags = {\n    \"k.io/a\" = \"v\"\n  }\n}\nlabels = {\n  \"app.io/name\" = \"web\"\n  ref = \"web\"\n}\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Single child mapping with keys that are not identifiers is not a block label",
		skipDoc:      true,
		input:        "a:\n  n:\n    \"x y\": 1\n",
		expected:     "a {\n  n = {\n    \"x y\" = 1\n  }\n}\n",
		scenarioType: "encode",
	},
}

func unquotedExpressionsHclPreferences() HclPreferences {
	prefs := ConfiguredHclPreferences.Copy()
	prefs.SecurityAllowUnquotedExpressions = true
	return prefs
}

// editingHclPreferences are for writing HCL that was read from HCL
func editingHclPreferences(allowUnquoted bool) HclPreferences {
	prefs := ConfiguredHclPreferences.Copy()
	prefs.AllowTypedExpressions = true
	prefs.SecurityAllowUnquotedExpressions = allowUnquoted
	return prefs
}

func setUpHclScenario(t *testing.T, s formatScenario) {
	for name, value := range s.environmentVariables {
		t.Setenv(name, value)
	}
	if s.valuesFile != "" {
		test.AssertResult(t, nil, os.WriteFile("values.yml", []byte(s.valuesFile), 0600))
		t.Cleanup(func() { os.Remove("values.yml") })
	}
}

func testHclScenario(t *testing.T, s formatScenario) {
	setUpHclScenario(t, s)
	var decoder Decoder
	encoder := NewHclEncoder(ConfiguredHclPreferences)
	switch s.scenarioType {
	case "decode":
		result := mustProcessFormatScenario(s, NewHclDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))
		test.AssertResultWithContext(t, s.expected, result, s.description)
		return
	case "roundtrip":
		decoder = NewHclDecoder()
		encoder = NewHclEncoder(editingHclPreferences(false))
	case "roundtrip-unquoted":
		decoder = NewHclDecoder()
		encoder = NewHclEncoder(editingHclPreferences(true))
	case "encode":
		decoder = NewYamlDecoder(ConfiguredYamlPreferences)
	case "encode-unquoted":
		decoder = NewYamlDecoder(ConfiguredYamlPreferences)
		encoder = NewHclEncoder(unquotedExpressionsHclPreferences())
	case "encode-json":
		decoder = NewJSONDecoder()
	case "encode-json-unquoted":
		decoder = NewJSONDecoder()
		encoder = NewHclEncoder(unquotedExpressionsHclPreferences())
	case "encode-props":
		decoder = NewPropertiesDecoder()
	case "encode-toml":
		decoder = NewTomlDecoder()
	default:
		panic(fmt.Sprintf("unhandled scenario type %q", s.scenarioType))
	}

	if s.expectedError != "" {
		_, err := processFormatScenario(s, decoder, encoder)
		if err == nil {
			t.Errorf("%v: expected error containing %q, got none", s.description, s.expectedError)
		} else if !strings.Contains(err.Error(), s.expectedError) {
			t.Errorf("%v: expected error containing %q, got %q", s.description, s.expectedError, err.Error())
		}
		return
	}
	test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, decoder, encoder), s.description)
}

func documentHclScenario(t *testing.T, w *bufio.Writer, i interface{}) {
	s := i.(formatScenario)
	setUpHclScenario(t, s)

	if s.skipDoc {
		return
	}
	switch s.scenarioType {
	case "", "decode":
		documentHclDecodeScenario(w, s)
	case "roundtrip":
		documentHclRoundTripScenario(w, s, "", NewHclEncoder(editingHclPreferences(false)))
	case "roundtrip-unquoted":
		documentHclRoundTripScenario(w, s, " --security-allow-unquoted-hcl-expressions", NewHclEncoder(editingHclPreferences(true)))
	case "encode":
		documentHclEncodeScenario(w, s, "yaml", "sample.yml", "", NewYamlDecoder(ConfiguredYamlPreferences), NewHclEncoder(ConfiguredHclPreferences))
	case "encode-unquoted":
		documentHclEncodeScenario(w, s, "yaml", "sample.yml", " --security-allow-unquoted-hcl-expressions", NewYamlDecoder(ConfiguredYamlPreferences), NewHclEncoder(unquotedExpressionsHclPreferences()))
	case "encode-json":
		documentHclEncodeScenario(w, s, "json", "sample.json", "", NewJSONDecoder(), NewHclEncoder(ConfiguredHclPreferences))
	case "encode-json-unquoted":
		documentHclEncodeScenario(w, s, "json", "sample.json", " --security-allow-unquoted-hcl-expressions", NewJSONDecoder(), NewHclEncoder(unquotedExpressionsHclPreferences()))
	default:
		panic(fmt.Sprintf("unhandled scenario type %q", s.scenarioType))
	}
}

func documentHclDecodeScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.hcl file of:\n")
	writeOrPanic(w, fmt.Sprintf("```hcl\n%v\n```\n", s.input))

	writeOrPanic(w, "then\n")
	expression := s.expression
	if s.expression != "" {
		expression = fmt.Sprintf(" '%v'", s.expression)
	}
	writeOrPanic(w, fmt.Sprintf("```bash\nyq -oy%v sample.hcl\n```\n", expression))
	writeOrPanic(w, "will output\n")

	writeOrPanic(w, fmt.Sprintf("```yaml\n%v```\n\n", mustProcessFormatScenario(s, NewHclDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))))
}

func documentHclRoundTripScenario(w *bufio.Writer, s formatScenario, flags string, encoder Encoder) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.hcl file of:\n")
	writeOrPanic(w, fmt.Sprintf("```hcl\n%v\n```\n", s.input))
	if s.valuesFile != "" {
		writeOrPanic(w, "and a values.yml file of:\n")
		writeOrPanic(w, fmt.Sprintf("```yaml\n%v```\n", s.valuesFile))
	}

	writeOrPanic(w, "then\n")
	expression := s.expression
	if s.expression != "" {
		expression = fmt.Sprintf(" '%v'", s.expression)
	}
	env := ""
	for name, value := range s.environmentVariables {
		env = fmt.Sprintf("%v=\"%v\" ", name, value)
	}
	writeOrPanic(w, fmt.Sprintf("```bash\n%vyq%v%v sample.hcl\n```\n", env, flags, expression))
	writeOrPanic(w, "will output\n")

	writeOrPanic(w, fmt.Sprintf("```hcl\n%v```\n\n", mustProcessFormatScenario(s, NewHclDecoder(), encoder)))
}

func documentHclEncodeScenario(w *bufio.Writer, s formatScenario, format string, filename string, flags string, decoder Decoder, encoder Encoder) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, fmt.Sprintf("Given a %v file of:\n", filename))
	writeOrPanic(w, fmt.Sprintf("```%v\n%v```\n", format, s.input))

	writeOrPanic(w, "then\n")
	writeOrPanic(w, fmt.Sprintf("```bash\nyq -o=hcl%v %v\n```\n", flags, filename))
	writeOrPanic(w, "will output\n")

	writeOrPanic(w, fmt.Sprintf("```hcl\n%v```\n\n", mustProcessFormatScenario(s, decoder, encoder)))
}

func encodeHclForWarningTest(t *testing.T, prefs HclPreferences, input string) string {
	t.Helper()
	result, err := processFormatScenario(formatScenario{input: input}, NewYamlDecoder(ConfiguredYamlPreferences), NewHclEncoder(prefs))
	test.AssertResult(t, nil, err)
	return result
}

func TestHclEncoderWarnsOnceWhenQuotingExpressions(t *testing.T) {
	defer func() { showHclQuotedExpressionWarning = true }()

	showHclQuotedExpressionWarning = true
	encodeHclForWarningTest(t, unquotedExpressionsHclPreferences(), "a: upper(x)\n")
	test.AssertResult(t, true, showHclQuotedExpressionWarning)
	encodeHclForWarningTest(t, ConfiguredHclPreferences, "a: hello world\nb: 'upper(x)'\n")
	test.AssertResult(t, true, showHclQuotedExpressionWarning)

	test.AssertResult(t, "a = \"upper(x)\"\n", encodeHclForWarningTest(t, ConfiguredHclPreferences, "a: upper(x)\n"))
	test.AssertResult(t, false, showHclQuotedExpressionWarning)
}

func TestHclEncoderDoesNotWarnForBareIdentifiersOrHclLiterals(t *testing.T) {
	defer func() { showHclQuotedExpressionWarning = true }()

	showHclQuotedExpressionWarning = true
	test.AssertResult(t, "env = \"prod\"\nname = \"my-bucket\"\nregion = \"us-east-1\"\n",
		encodeHclForWarningTest(t, ConfiguredHclPreferences, "env: prod\nname: my-bucket\nregion: us-east-1\n"))
	result, err := processFormatScenario(formatScenario{input: `a = "$${x}"`}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
	test.AssertResult(t, nil, err)
	test.AssertResult(t, "a = \"$${x}\"\n", result)
	test.AssertResult(t, true, showHclQuotedExpressionWarning)
}

func TestHclObjectKeysNamedForCanBeReadBack(t *testing.T) {
	jsonPrefs := NewDefaultJsonPreferences()
	jsonPrefs.Indent = 0
	jsonPrefs.ColorsEnabled = false

	for _, s := range []struct{ input, expected, readBack string }{
		{`{"o":[{"for":1,"b":2}]}`, "o = [{\n  \"for\" = 1\n  b = 2\n}]\n", `{"o":[{"for":1,"b":2}]}`},
		{`{"o":[{"b":1,"for":2}]}`, "o = [{\n  b = 1\n  for = 2\n}]\n", `{"o":[{"b":1,"for":2}]}`},
		{`{"o":[{"for":1,"b":2,"for":3}]}`, "o = [{\n  \"for\" = 3\n  b = 2\n}]\n", `{"o":[{"for":3,"b":2}]}`},
		{`{"o":[{"a":{"for":{"for":1}}}]}`, "o = [{\n  a = {\n    \"for\" = {\n      \"for\" = 1\n    }\n  }\n}]\n", `{"o":[{"a":{"for":{"for":1}}}]}`},
		{`{"o":{"for":1,"x/y":2}}`, "o = {\n  \"for\" = 1\n  \"x/y\" = 2\n}\n", `{"o":{"for":1,"x/y":2}}`},
		{`{"o":{"for":1,"b":2}}`, "o {\n  for = 1\n  b = 2\n}\n", `{"o":{"for":1,"b":2}}`},
	} {
		encoded, err := processFormatScenario(formatScenario{input: s.input}, NewJSONDecoder(), NewHclEncoder(ConfiguredHclPreferences))
		test.AssertResult(t, nil, err)
		test.AssertResult(t, s.expected, encoded)

		readBack, err := processFormatScenario(formatScenario{input: encoded}, NewHclDecoder(), NewJSONEncoder(jsonPrefs))
		test.AssertResult(t, nil, err)
		test.AssertResult(t, s.readBack+"\n", readBack)
	}
}

// The YAML quoting style records which strings were text and which were expressions, so
// with the flag both must survive HCL -> YAML -> HCL wherever they are.
func TestHclRoundTripViaYamlWithUnquotedExpressions(t *testing.T) {
	for _, s := range []struct{ name, input string }{
		{"top level", "a = var.a\nb = \"us-east-1a\"\nc = \"x-${var.c}\"\n"},
		{"block", "resource \"aws_instance\" \"web\" {\n  a = data.x.id\n  b = \"t2\"\n  c = \"x-${var.c}\"\n}\n"},
		{"list", "zones = [var.a, \"us-east-1a\", \"x-${var.c}\", upper(var.d)]\n"},
		{"inline object", "tags = {\n  a = var.a\n  b = \"prod\"\n  c = \"x-${var.c}\"\n}\n"},
		{"list in block", "web {\n  sgs = [aws_sg.main.id, \"sg\", \"x-${var.c}\"]\n}\n"},
		{"inline object in block", "web {\n  tags = {\n    a = var.a\n    b = \"prod\"\n  }\n}\n"},
	} {
		t.Run(s.name, func(t *testing.T) {
			yaml, err := processFormatScenario(formatScenario{input: s.input}, NewHclDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))
			test.AssertResult(t, nil, err)

			result, err := processFormatScenario(formatScenario{input: yaml}, NewYamlDecoder(ConfiguredYamlPreferences), NewHclEncoder(unquotedExpressionsHclPreferences()))
			test.AssertResult(t, nil, err)
			test.AssertResult(t, s.input, result)
		})
	}
}

func TestHclEncoderLargeTemplateCandidates(t *testing.T) {
	input := "a: \"${(" + strings.Repeat("}", 40000) + "\"\n"
	for _, prefs := range []HclPreferences{ConfiguredHclPreferences, unquotedExpressionsHclPreferences()} {
		result, err := processFormatScenario(formatScenario{input: input}, NewYamlDecoder(ConfiguredYamlPreferences), NewHclEncoder(prefs))
		test.AssertResult(t, nil, err)
		test.AssertResult(t, "a = \"$${("+strings.Repeat("}", 40000)+"\"\n", result)
	}
}

func TestHclEncoderWarnsOnceWhenWritingObjects(t *testing.T) {
	defer func() { showHclObjectFallbackWarning = true }()

	showHclObjectFallbackWarning = true
	encodeHclForWarningTest(t, ConfiguredHclPreferences, "labels:\n  ok: 1\n")
	test.AssertResult(t, true, showHclObjectFallbackWarning)

	encodeHclForWarningTest(t, ConfiguredHclPreferences, "labels:\n  app.kubernetes.io/name: 1\n")
	test.AssertResult(t, false, showHclObjectFallbackWarning)
}

func TestHclEncoderCommentsCannotEmitHcl(t *testing.T) {
	key := createStringScalarNode("app_name")
	key.HeadComment = "# note $0\rinjected = 1\r\n  # indented\nother = 2"
	root := &CandidateNode{Kind: MappingNode, HeadComment: "root\nroot_injected = 1"}
	root.AddKeyValueChild(createStringScalarNode("x"), createScalarNode(1, "1"))
	root.AddKeyValueChild(key, createStringScalarNode("demo"))

	var buf bytes.Buffer
	err := NewHclEncoder(ConfiguredHclPreferences).Encode(&buf, root)

	test.AssertResult(t, nil, err)
	test.AssertResult(t, "# root\n# root_injected = 1\nx = 1\n# note $0\n# injected = 1\n# indented\n# other = 2\napp_name = \"demo\"\n", buf.String())
}

func TestHclExpressionAssignmentKeepsNonHclStyle(t *testing.T) {
	decoded, err := processFormatScenario(formatScenario{input: "b = foo"}, NewHclDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))
	test.AssertResult(t, nil, err)
	test.AssertResult(t, "b: foo\n", decoded)

	decoder := NewHclDecoder()
	test.AssertResult(t, nil, decoder.Init(strings.NewReader("b = foo")))
	hclRoot, err := decoder.Decode()
	test.AssertResult(t, nil, err)
	source := hclRoot.Content[1]

	target := createScalarNode("keep", "keep")
	target.Style = DoubleQuotedStyle
	target.UpdateFrom(source, assignPreferences{})

	test.AssertResult(t, "foo", target.Value)
	test.AssertResult(t, DoubleQuotedStyle, target.Style)
}

func TestHclAttributeOnlyUpdateDoesNotCopyRawExpression(t *testing.T) {
	decoder := NewHclDecoder()
	test.AssertResult(t, nil, decoder.Init(strings.NewReader("lit = \"$${x}\"\ntpl = \"${x}\"")))
	root, err := decoder.Decode()
	test.AssertResult(t, nil, err)
	lit, tpl := root.Content[1], root.Content[3]
	test.AssertResult(t, lit.Value, tpl.Value)

	lit.UpdateAttributesFrom(tpl, assignPreferences{})

	var buf bytes.Buffer
	test.AssertResult(t, nil, NewHclEncoder(ConfiguredHclPreferences).Encode(&buf, root))
	test.AssertResult(t, "lit = \"$${x}\"\ntpl = \"${x}\"\n", buf.String())
}

func TestHclEncoderPrintDocumentSeparator(t *testing.T) {
	encoder := NewHclEncoder(ConfiguredHclPreferences)
	var buf bytes.Buffer
	writer := bufio.NewWriter(&buf)

	err := encoder.PrintDocumentSeparator(writer)
	writer.Flush()

	test.AssertResult(t, nil, err)
	test.AssertResult(t, "", buf.String())
}

func TestHclEncoderPrintLeadingContent(t *testing.T) {
	encoder := NewHclEncoder(ConfiguredHclPreferences)
	var buf bytes.Buffer
	writer := bufio.NewWriter(&buf)

	err := encoder.PrintLeadingContent(writer, "some content")
	writer.Flush()

	test.AssertResult(t, nil, err)
	test.AssertResult(t, "", buf.String())
}

func TestHclEncoderCanHandleAliases(t *testing.T) {
	encoder := NewHclEncoder(ConfiguredHclPreferences)
	test.AssertResult(t, false, encoder.CanHandleAliases())
}

func TestHclStringsReplaceExpressions(t *testing.T) {
	const input = "size = var.small\nname = \"${var.env}-app\"\nlit = \"s\"\nl = [var.a, \"b\"]\nvariable \"x\" {\n  type = string\n}\n"
	for _, s := range []struct{ expression, from, to string }{
		{`.size = "var.large"`, `var.small`, `var.large`},
		{`.size |= "var.large"`, `var.small`, `var.large`},
		{`.size = ("var.large")`, `var.small`, `var.large`},
		{`with(.size; . = "var.large")`, `var.small`, `var.large`},
		{`.size = "a" | .size = "var.large"`, `var.small`, `var.large`},
		{`.size style="" | .size = "var.large"`, `var.small`, `var.large`},
		{`.size = "var.large" | ... style=""`, `var.small`, `var.large`},
		{`.size = "f(\"x\", [1])"`, `var.small`, `f("x", [1])`},
		{`.size = "\"${var.a}\""`, `var.small`, `"${var.a}"`},
		{`.size = "${var.env}-web"`, `var.small`, `"${var.env}-web"`},
		{`.size = "large"`, `var.small`, `large`},
		{`.size = "us-east-1"`, `var.small`, `us-east-1`},
		{`.size = "us-east-1" | .size style="double"`, `var.small`, `"us-east-1"`},
		{`.size = "text/plain"`, `var.small`, `text/plain`},
		{`.size = "1.10"`, `var.small`, `1.10`},
		{`.size = "-5"`, `var.small`, `-5`},
		{`.size = "2024-01-01"`, `var.small`, `2024-01-01`},
		{`.size = "012345678901"`, `var.small`, `012345678901`},
		{`.size = "true"`, `var.small`, `true`},
		{`.size = "null"`, `var.small`, `null`},
		{`.size = "each"`, `var.small`, `each`},
		{`.size = true`, `var.small`, `true`},
		{`.size = null`, `var.small`, `null`},
		{`.size = -5`, `var.small`, `-5`},
		{`.size = "t3.large"`, `var.small`, `t3.large`},
		{`.size = "t3.large" | .size style="double"`, `var.small`, `"t3.large"`},
		{`.size = "each.key"`, `var.small`, `each.key`},
		{`.size = "1 + var.n"`, `var.small`, `1 + var.n`},
		{`.size = "\"us-east-1\""`, `var.small`, `"us-east-1"`},
		{`.size = "var.a" | .size = "large"`, `var.small`, `large`},
		{`.size = "large" | .size = "var.a"`, `var.small`, `var.a`},
		{`.size = "60 * 60"`, `var.small`, `60 * 60`},
		{`.size = "(5)"`, `var.small`, `(5)`},
		{`.size = "(us-east-1)"`, `var.small`, `(us-east-1)`},
		{`.size = "!enabled"`, `var.small`, `!enabled`},
		{`.size = "a == b"`, `var.small`, `a == b`},
		{`.size = "var.large" | .size = "var.large"`, `var.small`, `var.large`},
		{`.l[0] = "for.x"`, `var.a, "b"`, `"for.x", "b"`},
		{`.l[0] = "\nfor"`, `var.a, "b"`, `"\nfor", "b"`},
		{`.variable.x.type = "for"`, `type = string`, `type = "for"`},
		{`.variable.x.type = "number"`, `type = string`, `type = number`},
		{`.variable.x.type = "list(string)" | .variable.x.type = "any"`, `type = string`, `type = any`},
		{`.variable.x.type = "5"`, `type = string`, `type = 5`},
		{`.size = "large" | .size style="double"`, `var.small`, `"large"`},
		{`.size = "large" | .size style="double" | ... style=""`, `var.small`, `large`},
		{`.name = "$${id}-${var.env}"`, `${var.env}-app`, `$${id}-${var.env}`},
		{`.name = "$${id}"`, `${var.env}-app`, `$${id}`},
		{`.name = "50%%{x}-$$${y}-$$-${var.env}"`, `${var.env}-app`, `50%%{x}-$$${y}-$$-${var.env}`},
		{`.name = "${var.env}-web" | .name style="double" | ... style=""`, `-app`, `-web`},
		{`.variable.x.type = "list(string)"`, `type = string`, `type = list(string)`},
		{`.name = "${var.env}-web"`, `-app`, `-web`},
		{`.name = "${var.env}-web" | ... style=""`, `-app`, `-web`},
		{`.name style="" | .name = "${var.env}-web"`, `-app`, `-web`},
		{`.name = "var.x"`, `"${var.env}-app"`, `"var.x"`},
		{`.l[] = "var.z"`, `[var.a, "b"]`, `[var.z, "var.z"]`},
		{`.size = "var.a" | .new = .size | del(.new)`, `var.small`, `var.a`},

		// not one valid expression, so quoted
		{`.size = "a b"`, `var.small`, `"a b"`},
		{`.size = "a, b"`, `var.small`, `"a, b"`},
		{`.size = "a\nb = 1"`, `var.small`, `"a\nb = 1"`},
		{`.size = "a # b"`, `var.small`, `"a # b"`},
		{`.size = ""`, `var.small`, `""`},
		{`.name = "a ${b"`, `"${var.env}-app"`, `"a $${b"`},

		// not replacing an expression
		{`.lit = "var.x"`, `"s"`, `"var.x"`},
		{`.lit = "var.x" | .lit style=""`, `"s"`, `var.x`},

		// what the command writes in quotes is HCL too
		{`.lit = "${var.x}"`, `"s"`, `"${var.x}"`},
		{`.lit = "$${var.x}"`, `"s"`, `"$${var.x}"`},
		{`.lit = "%{ if a }b%{ endif }%%{c}"`, `"s"`, `"%{ if a }b%{ endif }%%{c}"`},
		{`.lit = "a${var.x}" | .lit style="double"`, `"s"`, `"a${var.x}"`},
		{`.lit = "a${var.x}" | .lit style="single"`, `"s"`, `"a${var.x}"`},
		{`.lit = "\"${file(\"x\")}\"\n\\"`, `"s"`, `"\"${file("x")}\"\n\\"`},
		{`.lit += "-${var.x}"`, `"s"`, `"s-${var.x}"`},
		{`.lit = .lit + "-${var.x}"`, `"s"`, `"s-${var.x}"`},
		{`.lit = "${var.x}-\(.lit)"`, `"s"`, `"${var.x}-s"`},
		{`.lit |= sub("s", "${var.x}")`, `"s"`, `"${var.x}"`},
		{`.l = ["a", "${b}"]`, `[var.a, "b"]`, `["a", "${b}"]`},
		{`.size = "${var.x}-y" | .size style="double"`, `var.small`, `"${var.x}-y"`},
		{`.size = "$${x}" | .size style="double"`, `var.small`, `"$${x}"`},
		{`.size = "file(\"${x}\")" | .size style="double"`, `var.small`, `"file(\"${x}\")"`},
		{`.name = "${var.env}"`, `${var.env}-app`, `${var.env}`},
		// unless it is not valid
		{`.lit = "a ${b"`, `"s"`, `"a $${b"`},
		{`.lit = "%{ if a }"`, `"s"`, `"%%{ if a }"`},
		{`.lit = "${a b}"`, `"s"`, `"$${a b}"`},
		{`.size style="double" | .size = "var.x"`, `var.small`, `"var.x"`},
		{`.size = 5`, `var.small`, `5`},
	} {
		t.Run(s.expression, func(t *testing.T) {
			result, err := processFormatScenario(formatScenario{input: input, expression: s.expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
			test.AssertResult(t, nil, err)
			test.AssertResult(t, strings.Replace(input, s.from, s.to, 1), result)
		})
	}
}

func TestHclDebugLogsExplainQuoting(t *testing.T) {
	originalLogger, originalLevel := log.slogger, log.GetLevel()
	t.Cleanup(func() {
		log.SetSlogger(originalLogger)
		log.SetLevel(originalLevel)
	})
	t.Setenv("X", "file(1)")

	for _, s := range []struct {
		input, expression string
		allowUnquoted     bool
		expected          string
	}{
		{"a = var.b", `.`, false, `keeping var.b from the file`},
		{"a = var.b", `.a = "var.c"`, false, `writing "var.c" as code or a template: it comes from the yq command`},
		{"a = var.b", `.a = strenv(X)`, false, `writing "file(1)" as code or a template: it comes from the yq command`},
		{"a = var.b", `.a = "us-east-1"`, false, `writing "us-east-1" as code or a template: it comes from the yq command`},
		{"a = var.b", `.a = "f("`, false, `writing "f(" as text: cannot encode "f(" as an HCL expression: `},
		{"a = var.b", `.a = "var.c" | .a style="double"`, false, `writing "var.c" as text: it replaces text or a template, comes from text or has a quoted style`},
		{"a = var.b", `.a style="double"`, false, `writing "var.b" as text: it replaces text or a template, comes from text or has a quoted style`},
		{`a = "b"`, `.a = "var.c"`, false, `writing "var.c" as text: it replaces text or a template, comes from text or has a quoted style`},
		{`a = "b"`, `.a = "var.c" | .a style=""`, false, `writing "var.c" as code or a template: it comes from the yq command`},
		{`a = "$${b} ${c}"`, `.a += "d"`, false, `writing "${b} ${c}d" as text: yq cannot tell which parts of it were escaped in the file`},
		{"", `.a = "var.c"`, false, `writing "var.c" as code or a template: it comes from the yq command`},
		{"", `.a = "string"`, false, `writing "string" as text: it looks like plain text`},
		{`a = "b.c"`, `.a style=""`, true, `writing "b.c" as code: --security-allow-unquoted-hcl-expressions is set`},
		{`a = "b"`, `.a = "${c"`, false, `writing "${c" as text: it is not a valid template: `},
	} {
		t.Run(s.input+" "+s.expression, func(t *testing.T) {
			var messages []string
			log.SetSlogger(slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
				if attr.Key == slog.MessageKey {
					messages = append(messages, attr.Value.String())
				}
				return attr
			}})))
			prefs := editingHclPreferences(s.allowUnquoted)
			run := func(level slog.Level) string {
				log.SetLevel(level)
				result, err := processFormatScenario(formatScenario{input: s.input + "\n", expression: s.expression}, NewHclDecoder(), NewHclEncoder(prefs))
				test.AssertResult(t, nil, err)
				return result
			}

			withDebug := run(slog.LevelDebug)
			messages = slices.DeleteFunc(messages, func(message string) bool {
				return !strings.HasPrefix(message, "HCL output: ") || strings.Contains(message, "Further warnings")
			})
			if len(messages) != 1 || !strings.HasPrefix(messages[0], "HCL output: "+s.expected) {
				t.Errorf("expected one message starting with %q, got %q", s.expected, messages)
			}
			test.AssertResult(t, withDebug, run(slog.LevelWarn))
		})
	}
}

// New strings are only code if they look like it. Strings that replace code do not need to.
func TestHclNewStringsAreCodeIfTheyLookLikeIt(t *testing.T) {
	for _, s := range []struct {
		value string
		code  bool
	}{
		{"var.x", true}, {"lower(var.x)", true}, {"list(string)", true}, {"1 + var.n", true}, {"(5)", true},
		{"a == b", true}, {"!enabled", true}, {"[var.a]", true}, {"example.com", true},
		{"hello", false}, {"us-east-1", false}, {"string", false}, {"1.10", false}, {"-5", false}, {"true", false},
		{"null", false}, {"2024-01-01", false}, {"text/plain", false}, {"60 * 60", false}, {"each", false},
	} {
		for _, expression := range []string{`.a = "%v"`, `.a = null | .a = "%v"`, `.a = 5 | .a = "%v"`, `. *= {"a": "%v"}`, `.b = ["%v"] | .a = .b[0] | del(.b)`, `.a = "" + "%v"`} {
			for allowUnquoted, code := range map[bool]bool{false: s.code, true: true} {
				expected := "a = \"" + s.value + "\"\n"
				if code {
					expected = "a = " + s.value + "\n"
				}
				result, err := processFormatScenario(formatScenario{input: "\n", expression: fmt.Sprintf(expression, s.value)}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(allowUnquoted)))
				test.AssertResult(t, nil, err)
				test.AssertResultWithContext(t, expected, result, expression+" "+s.value)
			}
		}
	}
}

// Without AllowTypedExpressions, even HCL input only keeps the code that was there.
func TestHclTypedExpressionsNeedThePreference(t *testing.T) {
	result, err := processFormatScenario(formatScenario{
		input:      "size = var.small\nname = \"${var.env}-app\"\nkeep = var.keep\n",
		expression: `.size = "var.large" | .name |= sub("app", "web") | .new = "var.new" | .new style=""`,
	}, NewHclDecoder(), NewHclEncoder(NewDefaultHclPreferences()))
	test.AssertResult(t, nil, err)
	test.AssertResult(t, "size = \"var.large\"\nname = \"$${var.env}-web\"\nkeep = var.keep\nnew = \"var.new\"\n", result)
}

func TestHclPreferencesCopy(t *testing.T) {
	prefs := HclPreferences{ColorsEnabled: true, SecurityAllowUnquotedExpressions: true, AllowTypedExpressions: true, MaxLoopIterations: 5}
	test.AssertResult(t, prefs, prefs.Copy())
}

func TestHclUnchangedValuesKeepTheirSource(t *testing.T) {
	const input = "region = var.region\nname = \"${var.env}-app\"\nescaped = \"$${x}\"\nboth = \"$${x}-${y}\"\ndoc = <<EOT\nhi ${v}\nEOT\ntext = <<EOT\nhi\nEOT\nl = [var.a, \"b\", \"${c}\"]\nblock {\n  k = upper(var.k)\n}\n"
	t.Setenv("REGION", "var.region")
	t.Setenv("NAME", "${var.env}-app")
	t.Setenv("ESCAPED", "${x}")
	t.Setenv("BOTH", "${x}-${y}")
	for _, s := range []struct{ expression, from, to string }{
		{`(.. | select(tag == "!!str")) |= sub("nginx:1.0", "nginx:2.0")`, "", ""},
		{`(.. | select(tag == "!!str")) |= to_string`, "", ""},
		{`(.. | select(tag == "!!str")) |= . + ""`, "", ""},
		{`(.. | select(tag == "!!str")) += ""`, "", ""},
		{`(.. | select(tag == "!!str")) |= "\(.)"`, "", ""},
		{`(.. | select(tag == "!!str")) |= (@base64 | @base64d)`, "", ""},
		{`(.region, .name, .l[], .block.k) |= (trim | downcase)`, "", ""},
		{`.block |= map_values(downcase)`, "", ""},
		{`.block |= with_entries(.value |= downcase)`, "", ""},
		{`with(.region; . = sub("a match", ""))`, "", ""},
		{`.region = (.region | downcase)`, "", ""},
		{`... style="" | (.region, .name, .escaped) |= trim`, "", ""},
		{`(.region, .name, .escaped) |= trim | ... style=""`, "", ""},

		// typing the same value
		{`.region = strenv(REGION) | .name = strenv(NAME)`, "", ""},
		{`.region = "var.region" | .name = "${var.env}-app" | .doc = "hi ${v}\n" | .text = "hi\n"`, "", ""},
		// ${ is live when it is typed
		{`.escaped = "${x}"`, `escaped = "$${x}"`, `escaped = "${x}"`},
		{`.escaped = strenv(ESCAPED)`, `escaped = "$${x}"`, `escaped = "${x}"`},
		{`.both = "${x}-${y}"`, `"$${x}-${y}"`, `"${x}-${y}"`},
		{`.both = strenv(BOTH)`, `"$${x}-${y}"`, `"${x}-${y}"`},
		{`.region |= "x" + . | .region |= sub("^x", "")`, "", ""},
		{`.name = "a" | .name = strenv(NAME)`, "", ""},

		// an explicit style still gives text
		{`.region style="double" | .region |= trim`, `region = var.region`, `region = "var.region"`},
		{`.region |= trim | .region style="double"`, `region = var.region`, `region = "var.region"`},
		{`.region |= (trim | . style="double")`, `region = var.region`, `region = "var.region"`},
		// and templates and text already have quotes
		{`(.name, .escaped, .both) style="double"`, "", ""},
		{`(.name, .escaped, .both) style="single"`, "", ""},
		{`(.doc, .text) style="double"`, "", ""},
		// until it is cleared
		{`.region style="double" | ... style=""`, "", ""},
		{`.region |= (trim | . style="double") | ... style=""`, "", ""},
		{`.region tag="!custom" | .region |= trim | .region tag="!!str"`, "", ""},
	} {
		t.Run(s.expression, func(t *testing.T) {
			result, err := processFormatScenario(formatScenario{input: input, expression: s.expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
			test.AssertResult(t, nil, err)
			test.AssertResult(t, strings.Replace(input, s.from, s.to, 1), result)
		})
	}
}

func TestHclCombinedValues(t *testing.T) {
	const input = "a = var.size # file(1)\nn = 5\nid = \"web\"\nprice = \"price$\"\nbrace = \"{file(1)}\"\ngap = \"$X{file(1)}\"\nl = [var.main, \"${v}-x\", \"main.tf\"]\nany = a /* why */ || b\n"
	for _, s := range []struct {
		expression    string
		allowUnquoted bool
		expected      string
	}{
		// what describes code is not code
		{`.x = (.a | kind)`, false, `"scalar"`},
		{`.x = (.a | tag)`, false, `"!!str"`},
		{`.x = (.a | line_comment)`, false, `"file(1)"`},
		{`.x = (.a | @base64)`, false, `"dmFyLnNpemU="`},
		{`.x = (.a | length | tostring)`, false, `"8"`},

		// text from the file that only has a ${ once it is joined or changed
		{`.x = .price + .brace`, false, `"price$${file(1)}"`},
		{`.x = "\(.price)\(.brace)"`, false, `"price$${file(1)}"`},
		{`.x = (.gap | sub("X", ""))`, false, `"$${file(1)}"`},
		{`.x = ("" + .price + "") | .x += .brace`, false, `"price$${file(1)}"`},
		{`.x = (.price | split("") | join("")) + .brace`, false, `"price$${file(1)}"`},
		{`.x = ("" + .price) + ("" + .brace)`, false, `"price$${file(1)}"`},
		{`.x = "$" + .brace`, false, `"$${file(1)}"`},
		{`.x = "$\(.brace)"`, false, `"$${file(1)}"`},
		{`.x = 2 * (.brace + "$")`, false, `"{file(1)}$${file(1)}$"`},

		// a typed string is still typed with text from the file after it
		{`.x = "var." + .id`, false, `var.web`},
		{`.x = "var.\(.id)"`, false, `var.web`},
		{`.a = "var." + .id | .x = .a`, false, `var.web`},
		{`.x = "\(.id)"`, false, `"web"`},
		{`.a = "\(.id)" | .x = .a`, false, `web`},
		{`.x = "${v}-" + .id`, false, `"${v}-web"`},
		{`.id |= "var." + . | .x = .id`, false, `"var.web"`},
		{`.x = .id + ".name"`, false, `"web.name"`},
		{`.a = .id + ".name" | .x = .a`, false, `"web.name"`},
		{`.a += "." + .id | .x = .a`, false, `var.size.web`},
		{`.x = "\(.price){file(1)}" | .x |= sub("price", "")`, false, `"$${file(1)}"`},

		{`.x = (.l[1] | .[0:2]) + .brace[1:]`, false, `"$${file(1)}"`},

		// but one that is typed is live
		{`.x = "$" + "{v}"`, false, `"${v}"`},
		{`.x = "$" + "{" + "v}"`, false, `"${v}"`},
		{`.x = 2 * "{v}$"`, false, `"{v}${v}$"`},
		{`.x = .price + "${v}"`, false, `"price$${v}"`},
		{`.x = .brace + "${v}"`, false, `"{file(1)}${v}"`},
		{`.x = "${v}-" + ("50% x" | split(" ") | .[0])`, false, `"${v}-50%"`},
		{`.x = .n + "-${v}"`, false, `"5-${v}"`},
		{`.x = "${v}-" + .n`, false, `"${v}-5"`},
		{`.x = 2 * "${v}"`, false, `"${v}${v}"`},

		// sub removes one $ from $$, and has groups such as ${1}
		{`.x = (.id | sub("web", "$${file(1)}"))`, false, `"$${file(1)}"`},
		{`.x = (.id | sub("(w)eb", "${1}-${v.w}"))`, false, `"w-${v.w}"`},
		// it only matters what the replacement is if it is used
		{`. as $r | .l |= map(sub("zzz", $r.id)) | .x = .l[0]`, false, `var.main`},

		{`.x = .any | .x = "a /* why */ || c"`, false, `a /* why */ || c`},
		{`.x = (["var.b"] | join(""))`, true, `var.b`},
		{`.x = (["var.b"] | join(""))`, false, `"var.b"`},
	} {
		result, err := processFormatScenario(formatScenario{input: input, expression: s.expression + ` | {"x": .x}`}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(s.allowUnquoted)))
		test.AssertResult(t, nil, err)
		test.AssertResultWithContext(t, "x = "+s.expected+"\n", result, s.expression)
	}
}

func TestHclEscapedTextIsNeverLive(t *testing.T) {
	const input = "lit = \"$${x}\"\nsize = var.a\nl = [\"$${x}\", \"$${x}\"]\n"
	for _, expression := range []string{
		`.lit |= sub("zz", "y")`,
		`.lit += "x"`,
		`.lit += "-${y}"`,
		`.new = .lit + "x"`,
		`.new = "\(.lit)x"`,
		`.new = "\(.lit)x\(.l[0][0:1])"`,
		`"${y}" as $y | .new = "\(.lit)-\($y)"`,
		`.new = "f(\"$${x}\")" | .new |= envsubst`,
		`.new = "${y}-\(.lit)"`,
		`.lit style="double"`,
		`.. style="double" | .size = .lit`,
		`.lit style="single" | .lit style=""`,
		`... style=""`,
		`.lit += "x" | ... style=""`,
		`.lit style="double" | .lit += "x" | .lit style=""`,
		`.new = (.lit | split("{") | join("{"))`,
		`.new = (.lit | split("") | map("\(.)") | join("")) | .new style=""`,
		`.new = ("\(.lit | @base64)" | @base64d)`,
		`.new = (.lit | @uri | @urid)`,
		`.new = (.lit | to_json | from_json) | .new style="double"`,
		`.new = ("a: '\(.lit)'" | from_yaml | .a)`,
		`.new = .lit[0:1] + .lit[1:]`,
		`.new = "$" + (.lit | sub("^.", ""))`,
		`.new = ("" + (.lit | split("") | .[0])) + ("" + (.lit | sub("^.", "")))`,
		`.new = "\(.lit[0:1])\(.lit[1:])"`,
		`.new = "\(.lit[0:1]){\(.lit[2:])"`,
		`.size = "var." + .lit`,
		`.size = "var.\(.lit)"`,
		`.new = 3 * .lit`,
		`.new = "\(.l)"`,
		`.new = (.l | to_json)`,
		`.t["$${x}"] = 1 | .new = (.t | keys | .[0]) | del(.t)`,
		`.lit |= sub("x", "y")`,
		`.size = .lit`,
		`.size = .lit + ""`,
		`.size = "" + .lit`,
		`.size += .lit`,
		`.size = "\(.lit)"`,
		`. as $r | .size |= sub("var.a", $r.lit)`,
		`.size = (.lit | sub("x", "y"))`,
		`.size = (.lit | split("x") | join("x"))`,
		`.size = (.l | join(","))`,
		`.size = (.lit | @base64 | @base64d)`,
		`.size = (.lit | to_json | from_json)`,
		`.size = (.lit | capture("(?P<a>.*)") | .a)`,
		`.size = (.lit | match(".*") | .string)`,
		`.size = (.l | to_yaml | from_yaml | .[0])`,
		`.size = (.l | unique | .[0])`,
		`.size = ({"a": .lit} | .a)`,
		`.size = (.lit // "x")`,
		`.size = (.lit | envsubst)`,
		`.size = (.lit * 2)`,
		`.lit style="double" | .size = .lit`,
		`.new = .lit`,
		`.new = (.l | join(","))`,
		`.new = ["\(.lit)"]`,
		`.l |= map(sub("x", "y"))`,
		`.l |= map(. + "")`,
		`.l[] |= upcase`,
		`.l += .lit`,
		`.l += [.lit]`,
		`.new = (.lit | [.] | .[0])`,
		`.new = (.l | with_entries(.value |= trim))`,
		`. *= {"size": .lit}`,
		`.lit as $x ireduce (.; .size = $x)`,
	} {
		for _, allowUnquoted := range []bool{false, true} {
			result, err := processFormatScenario(formatScenario{input: input, expression: expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(allowUnquoted)))
			test.AssertResult(t, nil, err)
			assertHclIsOnlyText(t, strings.Replace(result, "size = var.a\n", "", 1))
		}
	}
}

// Text that a command computes from text is text, and code it computes from code is code.
func TestHclListsKeepCodeAndText(t *testing.T) {
	const input = `l = ["file(1)", var.a, "main.tf"]` + "\nm = {\n  a = \"f(1)\"\n  b = var.b\n}\n"
	for _, s := range []struct{ expression, from, to string }{
		{`.l |= map(sub("zzz", "y"))`, "", ""},
		{`.l |= map(. + "")`, "", ""},
		{`.l |= map(trim)`, "", ""},
		{`.l |= map(select(. != "x"))`, "", ""},
		{`.l |= map(select(. == "x") // .)`, "", ""},
		{`.l |= map(. + "-${v}")`, `["file(1)", var.a, "main.tf"]`, `["file(1)-${v}", "var.a-${v}", "main.tf-${v}"]`},
		{`.l |= map(sub("a", "c"))`, `var.a, "main.tf"`, `vcr.c, "mcin.tf"`},
		{`.l |= map(upcase)`, `["file(1)", var.a, "main.tf"]`, `["FILE(1)", VAR.A, "MAIN.TF"]`},
		{`.l |= map(. + "[0]")`, `["file(1)", var.a, "main.tf"]`, `["file(1)[0]", var.a[0], "main.tf[0]"]`},
		{`.l |= sort_by(.)`, `var.a, "main.tf"`, `"main.tf", var.a`},
		{`.l |= reverse`, `["file(1)", var.a, "main.tf"]`, `["main.tf", var.a, "file(1)"]`},
		{`.l += ["var.b", "web"]`, `"main.tf"]`, `"main.tf", var.b, "web"]`},
		{`.m |= map_values(. + "[0]")`, "a = \"f(1)\"\n  b = var.b", "a = \"f(1)[0]\"\n  b = var.b[0]"},
	} {
		result, err := processFormatScenario(formatScenario{input: input, expression: s.expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		test.AssertResult(t, nil, err)
		test.AssertResultWithContext(t, strings.Replace(input, s.from, s.to, 1), result, s.expression)
	}
}

func TestHclSameValueFromOtherHclCopiesItsSource(t *testing.T) {
	const input = "escaped = \"$${x}\"\ntemplate = \"${x}\"\n"
	for expression, expected := range map[string]string{
		`.escaped = .template`:                  "escaped = \"${x}\"\ntemplate = \"${x}\"\n",
		`.template = "${y}" | .new = .template`: "escaped = \"$${x}\"\ntemplate = \"${y}\"\nnew = \"${y}\"\n",
		`.template = .escaped`:                  "escaped = \"$${x}\"\ntemplate = \"$${x}\"\n",
	} {
		result, err := processFormatScenario(formatScenario{input: input, expression: expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		test.AssertResult(t, nil, err)
		test.AssertResultWithContext(t, expected, result, expression)
	}
}

// Operators such as split and join do not say whether their result is code or text.
func TestHclValuesOfUnknownOrigin(t *testing.T) {
	const input = "size = var.small\ntext = \"var.text\"\nnote = \"$${file(1)}\"\ncond = \"$${file(1)}\" == var.x ? 1 : 2\n"
	for expression, expected := range map[string]string{
		// they replace code with code
		`.size |= (split(".") | .[1] = "large" | join("."))`:                    `size = var.large`,
		`.size = (["var","large"] | join("."))`:                                 `size = var.large`,
		`.size = "var.a" | .size |= (split(".") | .[1] = "large" | join("."))`:  `size = var.large`,
		`.size |= (match("[a-z]+$").string)`:                                    `size = small`,
		`.size |= (capture("(?P<a>[a-z]+)\\.(?P<b>.*)") | .a + "." + .b + "x")`: `size = var.smallx`,
		`.size = (.text | from_yaml)`:                                           `size = var.text`,
		`.size = (["a","b"] | join("-")) + "-${v}"`:                             `size = "a-b-${v}"`,
		`.new = (["a","b"] | join("-")) + "-${v}"`:                              `new = "a-b-${v}"`,
		// unless it is not valid
		`.size = (["hello","world"] | join(" "))`: `size = "hello world"`,
		// but not text, or a new value
		`.text |= (split(".") | join("."))`:       `text = "var.text"`,
		`.new = (.size | split(".") | join("."))`: `new = "var.small"`,
		// and escaped text is still escaped
		`.size = (.note | split("x") | join("x"))`: `size = "$${file(1)}"`,
		`.size = (.note | from_yaml | . + "-x")`:   `size = "$${file(1)}-x"`,
		`.new = (.cond | .[2:])`:                   `new = "$${file(1)}\" == var.x ? 1 : 2"`,
		`.size = (.cond | .[2:])`:                  `size = "$${file(1)}\" == var.x ? 1 : 2"`,
		`.new = "$" + (.cond | .[3:])`:             `new = "$${file(1)}\" == var.x ? 1 : 2"`,
		`.cond |= .[0:]`:                           `cond = "$${file(1)}" == var.x ? 1 : 2`,
	} {
		result := mustProcessFormatScenario(formatScenario{input: input, expression: expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		test.AssertResultComplexWithContext(t, true, slices.Contains(strings.Split(result, "\n"), expected), expression+" gave:\n"+result)
	}
}

// The output of a command could be made from escaped text, so it is only live when it replaces code.
func TestHclSystemOutput(t *testing.T) {
	printf := findExec(t, "printf")
	original := ConfiguredSecurityPreferences.EnableSystemOps
	ConfiguredSecurityPreferences.EnableSystemOps = true
	defer func() { ConfiguredSecurityPreferences.EnableSystemOps = original }()

	const input = "size = var.small\ntext = \"small\"\nnote = \"$${file(1)}\"\n"
	for _, s := range []struct{ target, output, expected string }{
		{".new", `.note`, `new = "$${file(1)}"`},
		{".text", `.note`, `text = "$${file(1)}"`},
		{".size", `.note`, `size = "$${file(1)}"`},
		{".new", `"var.large"`, `new = "var.large"`},
		{".text", `"var.large"`, `text = "var.large"`},
		{".size", `"var.large"`, `size = var.large`},
	} {
		expression := s.target + ` = system("` + printf + `"; ["%s", ` + s.output + `])`
		result := mustProcessFormatScenario(formatScenario{input: input, expression: expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		test.AssertResultComplexWithContext(t, true, slices.Contains(strings.Split(result, "\n"), s.expected), expression+" gave:\n"+result)
	}
}

// The tables in doc/usage/headers/hcl.md
func TestHclDocumentedQuoting(t *testing.T) {
	const input = "region = var.region\nplain = \"small\"\ntags = { Env = var.env, Owner = var.owner }\nlist = [var.a, var.b]\n"
	for expression, expected := range map[string]string{
		`.region = "var.other"`:                          `region = var.other`,
		`.region = "us-east-1"`:                          `region = us-east-1`,
		`.region = "us-east-1" | .region style="double"`: `region = "us-east-1"`,
		`.tags.Env = "prod"`:                             "tags = {\n  Env = prod\n  Owner = var.owner\n}",
		`.tags.Env = "prod" | .tags.Env style="double"`:  "tags = {\n  Env = \"prod\"\n  Owner = var.owner\n}",
		`.list[0] = "prod"`:                              `list = [prod, var.b]`,
		`.list[0] = "prod" | .list[0] style="double"`:    `list = ["prod", var.b]`,
		`.plain = "var.size"`:                            `plain = "var.size"`,
		`.plain = "var.size" | .plain style=""`:          `plain = var.size`,
		`.plain = "${var.size}-a"`:                       `plain = "${var.size}-a"`,
		`.plain = "$${HOME}"`:                            `plain = "$${HOME}"`,
		`.new = "var.size"`:                              `new = var.size`,
		`.new = "small"`:                                 `new = "small"`,
	} {
		result := mustProcessFormatScenario(formatScenario{input: input, expression: expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		test.AssertResultComplexWithContext(t, true, strings.Contains("\n"+result, "\n"+expected+"\n"), expression+" gave:\n"+result)
	}
	for value, expected := range map[string][]string{
		`var.size`:        {`"var.size"`, `var.size`},
		`example.com`:     {`"example.com"`, `example.com`},
		`"${var.size}-a"`: {`"$${var.size}-a"`, `"${var.size}-a"`},
	} {
		for i, prefs := range []HclPreferences{ConfiguredHclPreferences, unquotedExpressionsHclPreferences()} {
			result := mustProcessFormatScenario(formatScenario{input: "a: " + value}, NewYamlDecoder(ConfiguredYamlPreferences), NewHclEncoder(prefs))
			test.AssertResultWithContext(t, "a = "+expected[i]+"\n", result, value)
		}
	}
}

// The documented way to load values as text gives the same text as converting the file.
func TestHclLoadedValuesAsText(t *testing.T) {
	values := map[string]string{
		"yaml": `ref: var.x
quoted: "${var.q}"
directive: '%{ if x }a%{ endif }'
escaped: $${file(1)}
twice: $$${file(1)}
percent: '%%{ x }'
invalid: a ${b
block: |
  ${file(1)}
  two
numbers: [5, 1.5, "5", true, null]
nested:
  deep: {a: "${var.n}", "${file(2)}": file(2)}
list: [file(1), "${v}", {a: "%{ if y }"}]
`,
		"json": `{"ref": "var.x", "quoted": "${file(1)}", "escaped": "$${v}", "list": ["%{ if x }", {"a": "${v}"}]}`,
	}
	t.Chdir(t.TempDir())
	for format, content := range values {
		test.AssertResult(t, nil, os.WriteFile("values.yml", []byte(content), 0600))
		decoder := NewYamlDecoder(ConfiguredYamlPreferences)
		converted := mustProcessFormatScenario(formatScenario{input: content}, decoder, NewHclEncoder(ConfiguredHclPreferences))
		loaded := mustProcessFormatScenario(formatScenario{input: "ref = var.a\n", expression: `. *= (` + loadHclValuesAsText + `)`},
			NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))

		toYaml := func(hcl string) string {
			return mustProcessFormatScenario(formatScenario{input: hcl, expression: `... style=""`}, NewHclDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))
		}
		test.AssertResultWithContext(t, toYaml(converted), toYaml(loaded), format)
		assertHclIsOnlyText(t, loaded)
	}
}

// Strings in the command, environment variables and loaded files all work the same way.
func TestHclTypedStringsReplaceExpressions(t *testing.T) {
	const evil = `file(var.secret)`
	setAllowLoadAnyPath(t, true)
	evilYaml := filepath.Join(t.TempDir(), "evil.yml")
	test.AssertResult(t, nil, os.WriteFile(evilYaml, []byte("size: "+evil+"\n"), 0600))
	t.Setenv("EVIL", evil)
	t.Setenv("EVIL_ASSIGNMENT", `.size = "`+evil+`"`)

	for _, expression := range []string{
		`.size = load("` + evilYaml + `").size`,
		`. *= load("` + evilYaml + `")`,
		`.size = (load_str("` + evilYaml + `") | sub("size: ", "") | trim)`,
		`.size = strenv(EVIL)`,
		`.size |= strenv(EVIL)`,
		`.size = env(EVIL)`,
		`.size = ("${EVIL}" | envsubst)`,
		`.size = "${EVIL}" | .size |= envsubst`,
		`.size = "\(strenv(EVIL))"`,
		`.size |= "\(strenv(EVIL))"`,
		`.size = "" + strenv(EVIL)`,
		`.size = "" | .size += strenv(EVIL)`,
		`.size = "file(" | .size += "var.secret)"`,
		`strenv(EVIL) as $x | .size = $x`,
		`"file(var.secret)" as $x | .size = $x`,
		`.size = "x" | .size = strenv(EVIL)`,
		`.size = "file(var.secret)" | .size = strenv(EVIL)`,
		`.size = ({"a": strenv(EVIL)} | .a)`,
		`.size = (null // strenv(EVIL))`,
		`.size = ("x", strenv(EVIL))`,
		`.size |= sub("var.small"; "file(var.secret)")`,
		`eval(strenv(EVIL_ASSIGNMENT))`,
		`"\(eval(strenv(EVIL_ASSIGNMENT)))" as $ignored | .`,
		`with_entries(select(.key == "size") |= (.value = strenv(EVIL)))`,
		`map_values(select(. == "var.small") |= strenv(EVIL))`,
	} {
		t.Run(expression, func(t *testing.T) {
			// text is still text
			for input, expected := range map[string]string{
				"size = var.small\ndata = \"" + evil + "\"\n":     "size = " + evil + "\n",
				"size = \"var.small\"\ndata = \"" + evil + "\"\n": "size = \"" + evil + "\"\n",
				"data = \"" + evil + "\"\n":                       "size = " + evil + "\n",
			} {
				if !strings.Contains(input, "size") && (strings.Contains(expression, "|=") || strings.Contains(expression, "map_values") || strings.Contains(expression, "with_entries")) {
					continue // these only change what is there
				}
				result, err := processFormatScenario(formatScenario{input: input, expression: expression + ` | {"size": .size}`}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
				test.AssertResult(t, nil, err)
				test.AssertResultWithContext(t, expected, result, input)
			}
		})
	}
}

func TestHclStringsThatAreStillQuoted(t *testing.T) {
	const evil = `file(var.secret)`
	for _, expression := range []string{
		// copied text stays text, even if its style is cleared
		`.size = .data`,
		`(.size, .data) as $item ireduce (.; .size = $item)`,
		`.size = .data | .size style=""`,
		// so does text with something added to it
		`.size = .data + ""`,
		`.size = (.data | sub("zz", "y"))`,
		`.data = "file(var.secret)" | .size = .data`,
		// quoted before it was replaced
		`.size style="double" | .size = "file(var.secret)"`,
	} {
		t.Run(expression, func(t *testing.T) {
			result, err := processFormatScenario(formatScenario{
				input:      "size = var.small\ndata = \"" + evil + "\"\n",
				expression: expression + ` | {"size": .size}`,
			}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
			test.AssertResult(t, nil, err)
			test.AssertResult(t, "size = \""+evil+"\"\n", result)
		})
	}
}

func assertHclIsOnlyText(t *testing.T, source string) {
	t.Helper()
	file, diags := hclsyntax.ParseConfig([]byte(source), "", hcl.InitialPos)
	if diags.HasErrors() {
		t.Fatalf("cannot parse %v: %v", source, diags)
	}
	var check func(body *hclsyntax.Body)
	check = func(body *hclsyntax.Body) {
		for _, attribute := range body.Attributes {
			// without variables or functions to use, this fails if there are any
			if _, diags := attribute.Expr.Value(nil); diags.HasErrors() {
				t.Errorf("%v is not only text in:\n%v", attribute.Name, source)
			}
		}
		for _, block := range body.Blocks {
			check(block.Body)
		}
	}
	check(file.Body.(*hclsyntax.Body))
}

// Other formats have no HCL code to replace, so whatever the command does, nothing from them, or
// in the command, is written as code.
func TestHclFromOtherFormatsIsOnlyText(t *testing.T) {
	t.Setenv("EVIL", "file(var.secret)")
	inputs := map[string]struct {
		decoder func() Decoder
		input   string
	}{
		"yaml":       {func() Decoder { return NewYamlDecoder(ConfiguredYamlPreferences) }, "size: file(var.secret)\nname: \"${var.env}\"\nstyles: ['var.a', f(1)]\nnest: {k: var.k, d: '%{ if x }y%{ endif }'}\n"},
		"block yaml": {func() Decoder { return NewYamlDecoder(ConfiguredYamlPreferences) }, "size: &a file(var.secret)\nname: >-\n  ${var.env}\nalias: *a\ntagged: !!str var.t\nnest:\n  k: |\n    ${file(1)}\n"},
		"json":       {NewJSONDecoder, `{"size": "file(var.secret)", "name": "${var.env}", "list": ["var.a", {"b": "f(1)"}], "nest": {"k": "var.k"}}`},
		"toml":       {NewTomlDecoder, "size = \"file(var.secret)\"\nname = '${var.env}'\nlist = [\"var.a\"]\n[nest]\nk = \"var.k\"\n"},
		"xml":        {func() Decoder { return NewXMLDecoder(ConfiguredXMLPreferences) }, "<size>file(var.secret)</size><name>${var.env}</name><nest><k>var.k</k></nest>"},
		"props":      {NewPropertiesDecoder, "size = file(var.secret)\nname = ${var.env}\nnest.k = var.k\n"},
		"ini":        {func() Decoder { return NewINIDecoder(ConfiguredINIPreferences) }, "size = file(var.secret)\nname = ${var.env}\n[nest]\nk = var.k\n"},
	}
	for format, source := range inputs {
		for _, expression := range []string{
			`.`,
			`... style=""`,
			`.size style="double" | ... style=""`,
			`.. style="literal" | ... style=""`,
			`(.. | select(tag == "!!str")) |= sub("var", "local")`,
			`(.. | select(tag == "!!str")) |= sub("zz", "y")`,
			`(.. | select(tag == "!!str")) |= trim | ... style=""`,
			`(.. | select(tag == "!!str")) += ""`,
			`.size += "[0]"`,
			`.size |= "1 + " + .`,
			`.size = "var.typed"`,
			`.size = "var.typed" | .size = "${var.typed}"`,
			`.size = strenv(EVIL) | .new = strenv(EVIL)`,
			`.size = .name | .name = .nest.k | ... style=""`,
			`. *= {"size": "var.b", "nest": {"k": "f(1)"}} | ... style=""`,
			`. * {"nest": {"k": .size}}`,
			`. as $d | {} | .size = $d.size | .size += "" | ... style=""`,
			`with_entries(.value |= .)`,
			`with_entries(.value |= (select(tag == "!!str") |= . + ""))`,
			`.nest |= map_values("${" + . + "}")`,
			`.nest |= with_entries(.value |= sub("var", "local")) | ... style=""`,
			`to_entries | from_entries`,
			`to_json | from_json`,
			`to_yaml | from_yaml | ... style=""`,
			`.size |= (@base64 | @base64d)`,
			`.size |= "\(.)"`,
			`.size |= envsubst`,
			`eval(".size = \"var.evil\"")`,
			`.size tag="!x" | .size |= trim | .size tag="!!str"`,
			`sort_keys(..)`,
			`explode(.)`,
			`. as $item ireduce ({}; . * $item) | ... style=""`,
		} {
			t.Run(format+" "+expression, func(t *testing.T) {
				for _, evaluate := range []func(string, string, Encoder, Decoder) (string, error){NewStringEvaluator().Evaluate, NewStringEvaluator().EvaluateAll} {
					result, err := evaluate(expression, source.input, NewHclEncoder(ConfiguredHclPreferences), source.decoder())
					test.AssertResult(t, nil, err)
					if !strings.Contains(result, "=") {
						t.Errorf("expected some attributes, got %q", result)
					}
					assertHclIsOnlyText(t, result)
				}
			})
		}
	}
}

func TestHclChangedExpressionsStayExpressions(t *testing.T) {
	const input = "region = var.region\nname = \"${var.env}-app\"\ncall = f(\"a\", \"file(x)\")\njoin = \"$X{v}-${w}\"\nswallow = \"${var.a}-file(x)}\"\nescaped = \"$${x}-${v}\"\nl = [var.a, \"lit\", \"${c}-lit\"]\nblock {\n  k = upper(var.k)\n}\n"
	for _, s := range []struct{ expression, from, to string }{
		{`.region |= sub("region", "zone")`, `var.region`, `var.zone`},
		{`.region |= sub("^", "1 + ")`, `= var.region`, `= 1 + var.region`},
		{`.region |= sub("var\\.(\\w+)", "local.$1")`, `var.region`, `local.region`},
		{`.region |= (sub("zz", "y") | sub("region", "zone") | sub("var", "local"))`, `var.region`, `local.zone`},
		{`.region |= sub("region", "zone") | .region |= sub("var", "local")`, `var.region`, `local.zone`},
		{`.region |= sub("region", "zone") | .region |= sub("zone", "region")`, "", ""},
		{`.region |= sub("region", "zone") | ... style=""`, `var.region`, `var.zone`},
		{`.region = (.region | sub("region", "zone"))`, `var.region`, `var.zone`},
		{`with(.block.k; . |= sub("var", "local"))`, `upper(var.k)`, `upper(local.k)`},
		{`.block |= map_values(sub("var", "local"))`, `upper(var.k)`, `upper(local.k)`},
		{`.block |= with_entries(.value |= sub("var", "local"))`, `upper(var.k)`, `upper(local.k)`},
		{`.l |= map(sub("var", "local"))`, `[var.a`, `[local.a`},
		{`(.. | select(tag == "!!str")) |= sub("[.]k", ".z")`, `var.k`, `var.z`},
		{`.call |= sub("\"a\"", "var.q")`, `f("a"`, `f(var.q`},
		{`.name |= sub("app", "web")`, `-app`, `-web`},
		{`.name |= sub("env", "stage")`, `var.env`, `var.stage`},
		{`.name |= sub("app", "${var.app}")`, `-app`, `-${var.app}`},
		{`.name |= sub("-app", "")`, `-app`, ``},
		{`.name |= sub("app", "say \"hi\"")`, `-app`, `-say \"hi\"`},
		{`.join |= sub("w", "z")`, `${w}`, `${z}`},
		{`.join |= sub("X", "Y")`, `$X{`, `$Y{`},

		// not valid, apart from the first
		{`.region |= sub("var.region", "us-east-1")`, `var.region`, `us-east-1`},
		{`.region = "f(1, /* a */ 2)"`, `var.region`, `"f(1, /* a */ 2)"`},
		{`.region |= sub("region", "a # b")`, `var.region`, `"var.a # b"`},
		{`.region |= sub("region", "a\nb = 1")`, `var.region`, `"var.a\nb = 1"`},
		{`.name |= sub("}", "")`, `${var.env}-app`, `$${var.env-app`},

		{`.region = "${v}-new" | .name = .region | .region = "var.region"`, `${var.env}-app`, `${v}-new`},
		{`.region = "var.new" | .block.k = .region | .region = "var.region"`, `upper(var.k)`, `var.new`},

		// templates with escapes
		{`.escaped |= sub("v", "w")`, `$${x}-${v}`, `$${x}-$${w}`},
		{`.escaped = "${new}"`, `$${x}-${v}`, `${new}`},
		{`.escaped = "new"`, `$${x}-${v}`, `new`},

		// changes made in other ways
		{`.region += "[0]"`, `var.region`, `var.region[0]`},
		{`.region |= "1 + " + .`, `= var.region`, `= 1 + var.region`},
		{`.region |= "\(.)[0]"`, `var.region`, `var.region[0]`},
		{`.region |= upcase`, `var.region`, `VAR.REGION`},
		{`.name += "-web"`, `-app`, `-app-web`},
		{`.l[] |= sub("var", "local")`, `[var.a`, `[local.a`},
		{`.l += "var.b"`, `"${c}-lit"]`, `"${c}-lit", var.b]`},
		{`. *= {"region": "var.zone"}`, `var.region`, `var.zone`},
		{`. * {"block": {"k": "var.z"}}`, `upper(var.k)`, `var.z`},

		// an explicit style still gives text
		{`.region |= sub("region", "zone") | .region style="double"`, `var.region`, `"var.zone"`},
		{`.region style="double" | .region |= sub("region", "zone")`, `var.region`, `"var.zone"`},
	} {
		t.Run(s.expression, func(t *testing.T) {
			result, err := processFormatScenario(formatScenario{input: input, expression: s.expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
			test.AssertResult(t, nil, err)
			test.AssertResult(t, strings.Replace(input, s.from, s.to, 1), result)
		})
	}
}

func TestHclChangedSources(t *testing.T) {
	for _, s := range []struct{ input, expression, expected string }{
		// text, and comments
		{"a = \"a X\"\n", `.a |= sub("X", "${file(1)}")`, "a = \"a ${file(1)}\"\n"},
		{"a = f(a, /* evil(1), */ b)\n", `.a |= sub("/[*]|[*]/", "")`, "a = f(a,  evil(1),  b)\n"},
		{"a = \"\\U00000024{evil(1)} ${v}\"\n", `.a |= sub("v}", "w}")`, "a = \"$${evil(1)} $${w}\"\n"},

		// directives
		{"a = \"%{ if v }1\\nimage app%{ endif }\"\n", `.a |= sub("app", "web")`, "a = \"%%{ if v }1\\\\nimage web%%{ endif }\"\n"},
		{"a = <<EOT\n%{ for x in v ~}\n  app\n%{ endfor ~}\nEOT\n", `.a |= sub("app", "web")`, "a = \"%%{ for x in v ~}\\n  web\\n%%{ endfor ~}\"\n"},

		{"a = \"${v}app\"\n", `.a |= sub("app", "%{ if v }web%{ endif }")`, "a = \"${v}%{ if v }web%{ endif }\"\n"},

		// a style set before the substitution
		{"a = var.b\n", `.a style="double" | .a |= sub("b", "c") | ... style=""`, "a = var.c\n"},

		// constants and split expressions
		{"a = \"${5}-${true}-${var.x}-app\"\n", `.a |= sub("app", "web")`, "a = \"${5}-${true}-${var.x}-web\"\n"},
		{"a = [v\n  || w, \"b\"]\n", `.a[0] |= sub("w", "x")`, "a = [(v\n  || x), \"b\"]\n"},
		{"a = f(<<EOT\n$${x} app\nEOT\n, v)\n", `.a |= sub("app", "web")`, "a = f(<<EOT\n$${x} web\nEOT\n, v)\n"},
		{"a = f(\n  var.a,\n  var.b\n)\n", `.a |= sub("var.b", "var.c")`, "a = f(\n  var.a,\n  var.c\n)\n"},
		{"a = [f(v, # why\n  w), \"b\"]\n", `.a[0] = "x # y"`, "a = [\"x # y\", \"b\"]\n"},
		{"a = f(\n  var.a, # why\n  var.b\n)\n", `.a |= sub("var.b", "var.c")`, "a = f(\n  var.a, # why\n  var.c\n)\n"},

		// heredocs
		{"a = <<EOT\nhi ${v} app\nEOT\n", `.a |= sub("app", "web")`, "a = \"hi ${v} web\\n\"\n"},
		{"a = <<EOT\n$${x} ${v} app\nEOT\n", `.a |= sub("app", "web")`, "a = \"$${x} $${v} web\\n\"\n"},
		{"a = \"\\u0024{x} ${v}\"\n", `.a |= sub("v", "w")`, "a = \"$${x} $${w}\"\n"},
	} {
		result, err := processFormatScenario(formatScenario{input: s.input, expression: s.expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		test.AssertResult(t, nil, err)
		test.AssertResultWithContext(t, s.expected, result, s.input)
	}
}

func hclStringValue(t *testing.T, source string, context *hcl.EvalContext) (string, bool) {
	t.Helper()
	file, diags := hclsyntax.ParseConfig([]byte(source), "", hcl.InitialPos)
	if diags.HasErrors() {
		return "", false
	}
	attributes, diags := file.Body.JustAttributes()
	if diags.HasErrors() || attributes["a"] == nil {
		return "", false
	}
	value, diags := attributes["a"].Expr.Value(context)
	if diags.HasErrors() || value.Type() != cty.String {
		return "", false
	}
	return value.AsString(), true
}

// Changing one word of a template must change only that word in what it evaluates to.
func TestHclChangedTemplatesOnlyDifferByTheChange(t *testing.T) {
	random := rand.New(rand.NewSource(1)) // #nosec G404 -- repeatable test data
	context := &hcl.EvalContext{Variables: map[string]cty.Value{
		"v": cty.StringVal("value"),
		"t": cty.True,
		"l": cty.ListVal([]cty.Value{cty.StringVal("p"), cty.StringVal("q")}),
	}}
	shared := []string{"${v}", "${~ v}", "${v ~}", "${~ v ~}", `${"x ${v ~} "}`, "${5}", "${true}", "$", "%", "{", "}", " ", "é", "#", "%{ if t }", "%{ endif }", "%{ if t ~}", "%{~ endif ~}", "%{ for x in l ~}", "%{ endfor }"}
	quoted := []string{`\n`, `\t`, `\"`, `\\`, `\u00e9`, "$${v}", "%%{ if t }"}
	heredoc := []string{"\n", "\n  ", "\n      ", `"`, `\n`, "\n\n", "$${v}"}

	live := 0
	for range 6000 {
		format, pieces := `a = "%vAPP"`, quoted
		switch random.Intn(3) {
		case 1:
			format, pieces = "a = <<EOT\n  %vAPP\nEOT", heredoc
		case 2:
			format, pieces = "a = <<-EOT\n    %vAPP\n    EOT", heredoc
		}
		text := ""
		for range 1 + random.Intn(5) {
			choices := shared
			if random.Intn(3) == 0 {
				choices = pieces
			}
			text += choices[random.Intn(len(choices))]
		}
		input := strings.Replace(format, "%v", text, 1) + "\n"
		before, valid := hclStringValue(t, input, context)
		if !valid {
			continue
		}

		output, err := processFormatScenario(formatScenario{input: input, expression: `.a |= sub("APP", "WEB")`}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		after, valid := hclStringValue(t, output, context)
		if !valid {
			t.Fatalf("%q: cannot evaluate %q", input, output)
		}
		if strings.Contains(output, "$${") || strings.Contains(output, "%%{") {
			continue // written as text
		}
		if strings.Contains(output, "${") {
			live++
		}
		if expected := strings.ReplaceAll(before, "APP", "WEB"); after != expected {
			t.Fatalf("%q: %q evaluates to %q rather than %q", input, output, after, expected)
		}
	}
	if live < 1000 {
		t.Errorf("only %v results were templates, so this does not test much", live)
	}
}

// A value is still code or text after it is changed and then copied.
func TestHclChangedValuesKeepTheirKindWhenCopied(t *testing.T) {
	const input = "name = \"${var.env}-app\"\nnote = \"$${file(1)} \"\nplain = \"b\"\nsize = var.small\n"
	for _, s := range []struct{ expression, expected string }{
		// text
		{`.note |= trim | .name = .note | {"a": .name}`, `a = "$${file(1)}"`},
		{`.note |= trim | .size = .note | {"a": .size}`, `a = "$${file(1)}"`},
		{`.note |= trim | .size = .note | .name = .size | {"a": .name}`, `a = "$${file(1)}"`},
		{`.note |= trim | .size = .note | .size |= sub("1", "2") | {"a": .size}`, `a = "$${file(2)}"`},
		{`.note |= trim | .note as $x | .size = $x | {"a": .size}`, `a = "$${file(1)}"`},
		{`.note |= trim | .size = .note | {"a": .size}`, `a = "$${file(1)}"`},
		{`.note = "file(1)" | .size = .note | {"a": .size}`, `a = "file(1)"`},
		{`.plain = "${file(1)}" | .size = .plain | {"a": .size}`, `a = "${file(1)}"`},
		{`.plain += "${file(1)}" | .name = .plain | {"a": .name}`, `a = "b${file(1)}"`},
		{`.note |= trim | .new = .note | {"a": .new}`, `a = "$${file(1)}"`},
		{`.note |= trim | {"a": [.note, {"b": .note}]}`, "a = [\"$${file(1)}\", {\n  b = \"$${file(1)}\"\n}]"},
		{`.note |= trim | . *= {"size": .note} | {"a": .size}`, `a = "$${file(1)}"`},
		{`.size = "var.x" | .size style="double" | .name = .size | {"a": .name}`, `a = "var.x"`},
		{`.size = "var.x" | .name = .size | .name style="double" | {"a": .name}`, `a = "var.x"`},
		{`.name = "${q}" | .name style="single" | .note = .name | {"a": .note}`, `a = "${q}"`},

		// code
		{`.name = "${var.q}-app" | .size = .name | {"a": .size}`, `a = "${var.q}-app"`},
		{`.name = "${var.q}-app" | .size = .name | .size |= sub("q", "r") | {"a": .size}`, `a = "${var.r}-app"`},
		{`.name = "${var.q}-app" | .size = .name | .note = .size | {"a": .note} | ... style=""`, `a = "${var.q}-app"`},
		{`.size = "var.x" | .name = .size | {"a": .name}`, `a = var.x`},
		{`.size = "var.x" | .name = .size | .name += "[0]" | {"a": .name}`, `a = var.x[0]`},
		{`.size = "var.x" | .note = .size | {"a": .note}`, `a = var.x`},
		{`.size = "var.x" | .note = .size | .size = .note | {"a": .size} | ... style=""`, `a = var.x`},
		{`.size = "var.x" | .new = .size | {"a": .new}`, `a = var.x`},
		{`.size = "var.x" | {"a": [.size, {"b": .size}]}`, "a = [var.x, {\n  b = var.x\n}]"},
	} {
		result, err := processFormatScenario(formatScenario{input: input, expression: s.expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		test.AssertResult(t, nil, err)
		test.AssertResultWithContext(t, s.expected+"\n", result, s.expression)
	}
}

func TestHclWarningSaysWhyAStringIsText(t *testing.T) {
	originalLogger := log.slogger
	t.Cleanup(func() {
		log.SetSlogger(originalLogger)
		showHclQuotedExpressionWarning = true
	})
	const escapes = `as yq cannot tell which parts of it were escaped in the file. Edit it by hand instead. Further warnings are suppressed.`
	const invalid = `as it is not a valid template: `
	for _, s := range []struct{ input, expression, expected string }{
		{`a = "$${b} ${c}"`, `.a += "d"`, `writing "${b} ${c}d" as quoted text, ` + escapes},
		{`a = "%{ if b }c%{ endif }"`, `.a += "d"`, `writing "%{ if b }c%{ endif }d" as quoted text, ` + escapes},
		{`a = "$${b}"`, `.a += "${c}"`, `writing "${b}${c}" as quoted text, ` + escapes},
		{`a = "$${b}"`, `.d = "\(.a)-${c}"`, `writing "${b}-${c}" as quoted text, ` + escapes},
		{`a = "$${b}"`, `.d = ([.a] | join(","))`, `writing "${b}" as quoted text, ` + escapes},
		{`a = "b"`, `.a = "${c"`, `writing "${c" as quoted text, ` + invalid},
		// only the first is logged
		{`a = "$${b} ${c}"`, `.a += "d" | .e = "${e"`, `writing "${b} ${c}d" as quoted text, ` + escapes},
		// nothing surprising
		{`a = var.b`, `.a = "us-east-1" | .b = "prod" | .c = "1.10" | .d = "${d}" | .e = "var.e" | .e style="double"`, ``},
		{`a = "b"`, `.a = "var.c"`, ``},
		{`a = ["b.c", "$${b}"]`, `.a |= map(sub("b", "d"))`, ``},
		{`a = "$${b}"`, `.a += "c" | .d = .a`, ``},
	} {
		var messages []string
		log.SetSlogger(slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.MessageKey {
				messages = append(messages, strings.TrimPrefix(attr.Value.String(), "HCL output: "))
			}
			return attr
		}})))
		showHclQuotedExpressionWarning = true
		_, err := processFormatScenario(formatScenario{input: s.input + "\n", expression: s.expression}, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
		test.AssertResult(t, nil, err)
		actual := strings.Join(messages, "\n")
		if s.expected == "" || !strings.HasPrefix(actual, s.expected) {
			test.AssertResultWithContext(t, s.expected, actual, s.expression)
		}
	}
}

func TestHclEditsDoNotChangeOtherFormats(t *testing.T) {
	for _, s := range []struct{ expression, expected string }{
		{`.size = "var.large"`, "size: var.large\nname: \"${var.env}-app\"\n"},
		{`.name = "var.large"`, "size: var.small\nname: \"var.large\"\n"},
		{`.. |= select(tag == "!!str") |= trim`, "size: var.small\nname: \"${var.env}-app\"\n"},
		{`.size = "1.10"`, "size: \"1.10\"\nname: \"${var.env}-app\"\n"},
		{`.size = "var.large" | .name = .size`, "size: var.large\nname: \"var.large\"\n"},
		{`.name = "${q}" | .size = .name`, "size: \"${q}\"\nname: \"${q}\"\n"},
	} {
		result, err := processFormatScenario(formatScenario{input: "size = var.small\nname = \"${var.env}-app\"\n", expression: s.expression}, NewHclDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))
		test.AssertResult(t, nil, err)
		test.AssertResultWithContext(t, s.expected, result, s.expression)
	}
}

func TestHclEvaluatorsReplaceExpressions(t *testing.T) {
	const input, expression, expected = "size = var.small\n", `.size = "var.large"`, "size = var.large\n"

	result, err := NewStringEvaluator().Evaluate(expression, input, NewHclEncoder(editingHclPreferences(false)), NewHclDecoder())
	test.AssertResult(t, nil, err)
	test.AssertResult(t, expected, result)

	result, err = NewStringEvaluator().EvaluateAll(expression, input, NewHclEncoder(editingHclPreferences(false)), NewHclDecoder())
	test.AssertResult(t, nil, err)
	test.AssertResult(t, expected, result)
}

func TestHclFormatScenarios(t *testing.T) {
	for _, tt := range hclFormatScenarios {
		testHclScenario(t, tt)
	}
	genericScenarios := make([]interface{}, len(hclFormatScenarios))
	for i, s := range hclFormatScenarios {
		genericScenarios[i] = s
	}
	documentScenarios(t, "usage", "hcl", genericScenarios, documentHclScenario)
}

func TestHclSplitListExpressionsRoundTrip(t *testing.T) {
	for _, expression := range []string{
		"var.a\n  ? 1 : 2",
		"var.a\n  || var.b",
		"var.a ||\n  var.b",
		"var.a !=\n  var.b",
		"var.a\n  == var.b",
		"var.a # why\n  == var.b",
		"<<EOT\nhi\nEOT\n  == var.b",
		"var.a // why\n  || var.b",
		"var.a /* why\n  */ || var.b",
		"var.a\n  .c",
		"var.a\n  [0]",
		"var.a\n  [*].id",
		"f(1)\n  .c",
		"-\n  var.a",
		"var.a\r\n  || var.b",
		"var.a\n  ? 1 : <<EOT\n  hi\nEOT\n",
	} {
		for _, format := range []string{"l = [%v]", "l = [[%v], { k = [%v] }]", "l = [f(%v), (%v)]"} {
			input := strings.ReplaceAll(format, "%v", expression)
			for _, clearStyle := range []string{".", `... style=""`} {
				s := formatScenario{input: input, expression: clearStyle}
				once, err := processFormatScenario(s, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
				if err != nil {
					t.Errorf("%q: %v", input, err)
					continue
				}
				if strings.Count(once, expression) != strings.Count(input, expression) {
					t.Errorf("%q: expression changed in %q", input, once)
				}
				s.input = once
				twice, err := processFormatScenario(s, NewHclDecoder(), NewHclEncoder(editingHclPreferences(false)))
				if err != nil {
					t.Errorf("%q: cannot read back %q: %v", input, once, err)
				}
				test.AssertResultWithContext(t, once, twice, input)
			}
		}
	}
}

func TestHclExpressionTokensOnlyAcceptsOneExpression(t *testing.T) {
	for _, source := range []string{
		"a) || (b",
		"a)\nb = (c",
		"a\nb = c",
		"a\nb {\n}",
		"a\nb",
		"a, b",
		"a /*",
		"",
	} {
		if tokens, err := hclExpressionTokens(source, true); err == nil {
			t.Errorf("expected %q to be rejected, got %q", source, tokens.Bytes())
		}
	}
}

func TestHclNestedOutputChecksHeredocOnce(t *testing.T) {
	for name, brackets := range map[string][]string{"lists": {"[", "]"}, "objects": {"{ b = ", "}"}} {
		t.Run(name, func(t *testing.T) {
			allocations := func(depth int, value string) float64 {
				decoder := NewHclDecoder()
				source := "a = " + strings.Repeat(brackets[0], depth) + value + strings.Repeat(brackets[1], depth) + "\n"
				test.AssertResult(t, nil, decoder.Init(strings.NewReader(source)))
				root, err := decoder.Decode()
				test.AssertResult(t, nil, err)
				encoder := &hclEncoder{prefs: NewDefaultHclPreferences()}
				return testing.AllocsPerRun(5, func() {
					if _, err := encoder.hclValueTokens(root.Content[1]); err != nil {
						t.Error(err)
					}
				})
			}
			// the extra work for a heredoc, compared with a number, should not depend on how deeply it is nested
			heredocCost := func(depth int) float64 {
				return allocations(depth, "<<EOT\nhi\nEOT\n") - allocations(depth, "1")
			}
			shallow, deep := heredocCost(50), heredocCost(200)
			if deep > 2*shallow {
				t.Errorf("a heredoc took %v extra allocations at 50 levels but %v at 200", shallow, deep)
			}
		})
	}
}

func TestHclCommentsAreAddedInOnePass(t *testing.T) {
	allocations := func(attributes int) float64 {
		root := &CandidateNode{Kind: MappingNode}
		for i := range attributes {
			key := createStringScalarNode(fmt.Sprintf("k%d", i))
			key.HeadComment = "# about this"
			root.AddKeyValueChild(key, createStringScalarNode("v"))
		}
		encoder := NewHclEncoder(NewDefaultHclPreferences())
		return testing.AllocsPerRun(5, func() {
			if err := encoder.Encode(io.Discard, root); err != nil {
				t.Error(err)
			}
		})
	}
	// four times the comments should take about four times the work, not sixteen
	few, many := allocations(50), allocations(200)
	if many > 6*few {
		t.Errorf("writing 50 comments took %v allocations but 200 took %v", few, many)
	}
}
