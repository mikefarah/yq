package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
)

const mergeAnchorDocument = `base: &base {x: base, y: base}
other: &other {x: other, z: other}
before: {x: own, <<: *base}
after: {<<: *base, x: own}
list: {<<: [*base, *other], w: own}
nested: &nested {x: nested, <<: *base}
deep: {<<: *nested, y: own}
inline: {<<: {x: inline}, w: own}
last: {k: own, <<: *base}
`

func runMergeAnchorCommand(t *testing.T, file string, args ...string) string {
	t.Helper()
	previousYaml, previousJSON := yqlib.ConfiguredYamlPreferences, yqlib.ConfiguredJSONPreferences
	previousOutputFormat, previousIndent := outputFormat, indent
	defer func() {
		yqlib.ConfiguredYamlPreferences, yqlib.ConfiguredJSONPreferences = previousYaml, previousJSON
		outputFormat, indent = previousOutputFormat, previousIndent
	}()
	command := New()
	command.SilenceErrors = true
	command.SilenceUsage = true
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs(append(args, file))
	if err := command.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return output.String()
}

func TestMergeAnchorsFollowSpecByDefault(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sample.yml")
	if err := os.WriteFile(file, []byte(mergeAnchorDocument), 0600); err != nil {
		t.Fatal(err)
	}

	scenarios := []struct {
		name   string
		args   []string
		toSpec string // the default
		legacy string // --yaml-fix-merge-anchor-to-spec=false
	}{
		{
			name:   "read key before merge",
			args:   []string{".before.x"},
			toSpec: "own\n",
			legacy: "base\n",
		},
		{
			name:   "read key after merge",
			args:   []string{".after.x"},
			toSpec: "own\n",
			legacy: "own\n",
		},
		{
			name:   "read merge list",
			args:   []string{".list.x"},
			toSpec: "base\n",
			legacy: "other\n",
		},
		{
			name:   "read nested merge",
			args:   []string{".deep | [.x, .y]", "-o=json", "-I=0"},
			toSpec: "[\"nested\",\"own\"]\n",
			legacy: "[\"base\",\"own\"]\n",
		},
		{
			name:   "splat",
			args:   []string{".before[]"},
			toSpec: "own\nbase\n",
			legacy: "base\nbase\n",
		},
		{
			name:   "splat lists merged keys first",
			args:   []string{".last[]"},
			toSpec: "base\nbase\nown\n",
			legacy: "own\nbase\nbase\n",
		},
		{
			name:   "explode key before merge",
			args:   []string{"explode(.before) | .before"},
			toSpec: "{x: own, y: base}\n",
			legacy: "{x: base, y: base}\n",
		},
		{
			name:   "explode merge list",
			args:   []string{"explode(.list) | .list"},
			toSpec: "{x: base, y: base, z: other, w: own}\n",
			legacy: "{x: base, z: other, y: base, w: own}\n",
		},
		{
			name:   "explode inline merge",
			args:   []string{"explode(.inline) | .inline"},
			toSpec: "{x: inline, w: own}\n",
			legacy: "{w: own}\n",
		},
		{
			name:   "json",
			args:   []string{".before", "-o=json", "-I=0"},
			toSpec: "{\"x\":\"own\",\"y\":\"base\"}\n",
			legacy: "{\"x\":\"base\",\"y\":\"base\"}\n",
		},
		{
			name:   "json of the whole document",
			args:   []string{"[.][] | pick([\"base\", \"nested\", \"deep\"])", "-o=json", "-I=0"},
			toSpec: "{\"base\":{\"x\":\"base\",\"y\":\"base\"},\"nested\":{\"x\":\"nested\",\"y\":\"base\"},\"deep\":{\"x\":\"nested\",\"y\":\"own\"}}\n",
			legacy: "{\"base\":{\"x\":\"base\",\"y\":\"base\"},\"nested\":{\"x\":\"base\",\"y\":\"base\"},\"deep\":{\"x\":\"nested\",\"<<\":{\"x\":\"base\",\"y\":\"base\"},\"y\":\"own\"}}\n",
		},
		{
			name:   "assign key before merge",
			args:   []string{".before.x = \"new\" | .base, .before"},
			toSpec: "&base {x: base, y: base}\n{x: new, <<: *base}\n",
			legacy: "&base {x: new, y: base}\n{x: own, <<: *base}\n",
		},
		{
			name:   "assign merged key",
			args:   []string{".before.y = \"new\" | .base, .before"},
			toSpec: "&base {x: base, y: new}\n{x: own, <<: *base}\n",
			legacy: "&base {x: base, y: new}\n{x: own, <<: *base}\n",
		},
		{
			name:   "delete key before merge",
			args:   []string{"del(.before.x) | .base, .before"},
			toSpec: "&base {x: base, y: base}\n{<<: *base}\n",
			legacy: "&base {y: base}\n{x: own, <<: *base}\n",
		},
	}

	for _, scenario := range scenarios {
		for _, subcommand := range []string{"eval", "eval-all"} {
			t.Run(scenario.name+"/"+subcommand, func(t *testing.T) {
				args := append([]string{subcommand}, scenario.args...)
				if actual := runMergeAnchorCommand(t, file, args...); actual != scenario.toSpec {
					t.Errorf("by default: expected %q, got %q", scenario.toSpec, actual)
				}
				args = append(args, "--yaml-fix-merge-anchor-to-spec=false")
				if actual := runMergeAnchorCommand(t, file, args...); actual != scenario.legacy {
					t.Errorf("with the flag set to false: expected %q, got %q", scenario.legacy, actual)
				}
			})
		}
	}
}
