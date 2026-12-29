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
