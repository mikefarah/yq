# Load

The load operators allows you to load in content from another file.

Note that you can use string operators like `+` and `sub` to modify the value in the yaml file to a path that exists in your system.

You can load files of the following supported types:

|Format | Load Operator |
| --- | --- |
| Yaml | load |
| XML | load_xml |
| Properties | load_props |
| Plain String | load_str |
| Base64 | load_base64 |

Note that load_base64 only works for base64 encoded utf-8 strings.

## Samples files for tests:

### yaml

`../../examples/thing.yml`:

```yaml
a: apple is included
b: cool
```

### xml
`small.xml`:

```xml
<this>is some xml</this>
```

### properties
`small.properties`:

```properties
this.is = a properties file
```

### base64
`base64.txt`:
```
bXkgc2VjcmV0IGNoaWxsaSByZWNpcGUgaXMuLi4u
```

## Disabling file operators
If required, you can use the `--security-disable-file-ops` to disable file operations.

## Loading files outside the current directory
Load operators only read files within the current working directory by default, including its subdirectories. This
does not affect the files given to yq as arguments.

Use `--security-allow-load-dir` to allow another directory and its subdirectories as well. It can be repeated:

```bash
yq --security-allow-load-dir=/shared --security-allow-load-dir=/etc/config '.a = load("/shared/a.yml")' sample.yml
```

or set with the `YQ_SECURITY_ALLOW_LOAD_DIR` environment variable. Several directories are separated as in `PATH`: with
`:` on Linux and macOS, or `;` on Windows. The flag accepts such a list too, so directories with that character in their
name can't be used.

```bash
export YQ_SECURITY_ALLOW_LOAD_DIR=/shared:/etc/config
```

- Relative directories are resolved against the current directory, so after `cd app`, `--security-allow-load-dir=..`
  allows `load("../common.yml")`. Relative file names are still resolved against the current directory, not the allowed one.
- Symbolic links are followed only if they lead to a file within the current directory or an allowed directory.
- Upper and lower case must match, even on macOS file systems that ignore case.
- yq needs permission to list the allowed directory and the directories between it and the file. If you don't have that
  for a parent directory, allow a more specific one.
- Using the flag replaces the directories in the environment variable, rather than adding to them. It also takes
  precedence over `YQ_SECURITY_ALLOW_LOAD_ANY_PATH`.
- Empty entries are ignored, and directories that don't exist only matter to loads that need them.
- A file that can't be loaded gives the same error whether it is missing or not allowed, unless it is named directly in
  the current directory or an allowed one, without `..`.

The flag controls what can be read, but does not guarantee to hide what exists elsewhere: a file name that goes through
another directory or link and leads back into an allowed directory only loads if that directory or link exists.

Use `--security-allow-load-any-path` to allow load operators to read any path.

## Simple example
Given a sample.yml file of:
```yaml
myFile: examples/thing.yml
```
then
```bash
yq 'load(.myFile)' sample.yml
```
will output
```yaml
a: apple is included
b: cool.
```

## Replace node with referenced file
Note that you can modify the filename in the load operator if needed.

Given a sample.yml file of:
```yaml
something:
  file: thing.yml
```
then
```bash
yq '.something |= load("examples/" + .file)' sample.yml
```
will output
```yaml
something:
  a: apple is included
  b: cool.
```

## Replace _all_ nodes with referenced file
Recursively match all the nodes (`..`) and then filter the ones that have a 'file' attribute. 

Given a sample.yml file of:
```yaml
something:
  file: thing.yml
over:
  here:
    - file: thing.yml
```
then
```bash
yq '(.. | select(has("file"))) |= load("examples/" + .file)' sample.yml
```
will output
```yaml
something:
  a: apple is included
  b: cool.
over:
  here:
    - a: apple is included
      b: cool.
```

## Replace node with referenced file as string
This will work for any text based file

Given a sample.yml file of:
```yaml
something:
  file: thing.yml
```
then
```bash
yq '.something |= load_str("examples/" + .file)' sample.yml
```
will output
```yaml
something: |-
  a: apple is included
  b: cool.
```

## Load from XML
Given a sample.yml file of:
```yaml
cool: things
```
then
```bash
yq '.more_stuff = load_xml("examples/small.xml")' sample.yml
```
will output
```yaml
cool: things
more_stuff:
  this: is some xml
```

## Load from Properties
Given a sample.yml file of:
```yaml
cool: things
```
then
```bash
yq '.more_stuff = load_props("examples/small.properties")' sample.yml
```
will output
```yaml
cool: things
more_stuff:
  this:
    is: a properties file
```

## Merge from properties
This can be used as a convenient way to update a yaml document

Given a sample.yml file of:
```yaml
this:
  is: from yaml
  cool: ay
```
then
```bash
yq '. *= load_props("examples/small.properties")' sample.yml
```
will output
```yaml
this:
  is: a properties file
  cool: ay
```

## Load from base64 encoded file
Given a sample.yml file of:
```yaml
cool: things
```
then
```bash
yq '.more_stuff = load_base64("examples/base64.txt")' sample.yml
```
will output
```yaml
cool: things
more_stuff: my secret chilli recipe is....
```

## Loading files outside the current directory is rejected by default
Load operators only read paths within the current working directory.

Running
```bash
yq --null-input 'load("../outside.yml")'
```
will output
```bash
Error: failed to load ../outside.yml: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path
```

## Load files from another directory
Use `--security-allow-load-dir` to allow load operators to also read files in the given directory and its subdirectories. It can be repeated, or set with `YQ_SECURITY_ALLOW_LOAD_DIR`.

Given a sample.yml file of:
```yaml
myFile: ../../examples/thing.yml
```
then
```bash
yq --security-allow-load-dir=../../examples 'load(.myFile)' sample.yml
```
will output
```yaml
a: apple is included
b: cool.
```

## Loading files outside the allowed directories is rejected
The current directory is always allowed too.

Running
```bash
yq --security-allow-load-dir=../../examples --null-input 'load("../../examples/../go.mod")'
```
will output
```bash
Error: failed to load ../../examples/../go.mod: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path
```

## Load files outside the current directory
Use `--security-allow-load-any-path` to allow load operators to read paths outside the current working directory.

Given a sample.yml file of:
```yaml
myFile: ../../examples/thing.yml
```
then
```bash
yq --security-allow-load-any-path 'load(.myFile)' sample.yml
```
will output
```yaml
a: apple is included
b: cool.
```

## load() operation fails when security is enabled
Use `--security-disable-file-ops` to disable file operations for security.

Running
```bash
yq --null-input 'load("../../examples/thing.yml")'
```
will output
```bash
Error: file operations have been disabled
```

## load_str() operation fails when security is enabled
Use `--security-disable-file-ops` to disable file operations for security.

Running
```bash
yq --null-input 'load_str("../../examples/thing.yml")'
```
will output
```bash
Error: file operations have been disabled
```

## load_xml() operation fails when security is enabled
Use `--security-disable-file-ops` to disable file operations for security.

Running
```bash
yq --null-input 'load_xml("../../examples/small.xml")'
```
will output
```bash
Error: file operations have been disabled
```

## load_props() operation fails when security is enabled
Use `--security-disable-file-ops` to disable file operations for security.

Running
```bash
yq --null-input 'load_props("../../examples/small.properties")'
```
will output
```bash
Error: file operations have been disabled
```

## load_base64() operation fails when security is enabled
Use `--security-disable-file-ops` to disable file operations for security.

Running
```bash
yq --null-input 'load_base64("../../examples/base64.txt")'
```
will output
```bash
Error: file operations have been disabled
```

