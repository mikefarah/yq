package cmd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/pflag"
)

// dirListFlag is a repeatable flag whose values can also list several
// directories the way PATH does, so that they can come from one environment
// variable. Commas are not separators, as directory names can contain them.
type dirListFlag struct {
	dirs *[]string
}

func newDirListFlag(dirs *[]string) pflag.Value {
	*dirs = nil
	return &dirListFlag{dirs: dirs}
}

func (f *dirListFlag) String() string {
	return strings.Join(*f.dirs, string(os.PathListSeparator))
}

// Set adds the directories in value. Empty entries, such as after a trailing
// separator, are ignored rather than meaning the current directory.
func (f *dirListFlag) Set(value string) error {
	for _, dir := range filepath.SplitList(value) {
		if dir != "" {
			*f.dirs = append(*f.dirs, dir)
		}
	}
	return nil
}

func (*dirListFlag) Type() string {
	return "dir"
}
