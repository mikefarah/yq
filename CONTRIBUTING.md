# Contributing to yq

Thanks for wanting to help out! The best way to do that is to **raise an issue**.

## Pull requests are closed to outside contributors

Only collaborators can open pull requests on yq.

Most of the PRs I was getting were written with AI. I use AI to work on yq too, and I know the codebase, so it's quicker and safer for me to make a change myself than to review generated code from someone else. The most useful thing you can give me is a clear description of the problem, rather than the code to fix it.

This isn't a judgement on anyone who has sent a PR. yq is much better for all the contributions over the years, thank you :heart:

## How you can help

- **Report bugs** by [raising an issue](https://github.com/mikefarah/yq/issues/new/choose). A small input document, the command you ran, what you got and what you expected are worth more than a patch.
- **Suggest features** the same way. Tell me what you're trying to do and show an example of the input and output you'd like.
- **Support existing issues** with a :+1: or a comment about your use case. It helps me work out what to look at first.
- **Point out mistakes in the docs** by raising an issue with a link to the page.
- **Ask and answer questions** in [Discussions](https://github.com/mikefarah/yq/discussions).

If you've already worked out the cause of a bug, please put that in the issue, it's a big help. There's no need to include a patch.

Security vulnerabilities should be reported privately, see the [security policy](SECURITY.md).

A few things to know before raising an issue:
- **Version bumps** are handled by dependabot, so there's no need to raise an issue for those.
- **New release platforms** At this stage, yq is not going to maintain any other release platforms other than GitHub and Docker - that said, I'm more than happy to put other community maintained methods in the README for visibility :heart:

## Forks

yq is [MIT licensed](LICENSE), so you're welcome to fork it and make your own changes. The rest of this guide covers how to build, test and document them.

# Development

## Initial Setup

1. Install [Golang](https://golang.org/) (version 1.24.0 or later)
2. Run `scripts/devtools.sh` to install required development tools:
   - golangci-lint for code linting
   - gosec for security analysis
3. Run `make [local] vendor` to install vendor dependencies
4. Run `make [local] test` to ensure you can run the existing tests

## Development Workflow

1. **Write unit tests first** (see Testing section below)
2. **Make your code changes**
3. **Run tests and linting**: `make [local] test` (this runs formatting, linting, security checks, and tests)

## Make Commands

- Use `make [local] <command>` for local development (runs in Docker container)
- Use `make <command>` for CI/CD environments
- Common commands:
  - `make [local] vendor` - Install dependencies
  - `make [local] test` - Run all checks and tests
  - `make [local] build` - Build the yq binary
  - `make [local] format` - Format code
  - `make [local] check` - Run linting and security checks

# Code Quality

## Linting and Formatting

The project uses strict linting rules defined in `.golangci.yml`. All code must pass:

- **Code formatting**: gofmt, goimports, gci
- **Linting**: revive, errorlint, gosec, misspell, and others
- **Security checks**: gosec security analysis
- **Spelling checks**: misspell detection

Run `make [local] check` to verify your code meets all quality standards.

## Code Style Guidelines

- Follow standard Go conventions
- Use meaningful variable names
- Add comments for public functions and complex logic
- Keep functions focused and reasonably sized
- Use the project's existing patterns and conventions

# Testing

## Test Structure

Tests in yq use the `expressionScenario` pattern. Each test scenario includes:
- `expression`: The yq expression to test
- `document`: Input YAML/JSON (optional)
- `expected`: Expected output
- `skipDoc`: Whether to skip documentation generation

## Writing Tests

1. **Find the appropriate test file** (e.g., `operator_add_test.go` for addition operations)
2. **Add your test scenario** to the `*OperatorScenarios` slice
3. **Run the specific test**: `go test -run TestAddOperatorScenarios` (replace with appropriate test name)
4. **Verify documentation generation** (see Documentation section)

## Test Examples

```go
var addOperatorScenarios = []expressionScenario{
    {
        skipDoc:    true,
        expression: `"foo" + "bar"`,
        expected: []string{
            "D0, P[], (!!str)::foobar\n",
        },
    },
    {
        document:   "apples: 3",
        expression: `.apples + 3`,
        expected: []string{
            "D0, P[apples], (!!int)::6\n",
        },
    },
}
```

## Running Tests

- **All tests**: `make [local] test`
- **Specific test**: `go test -run TestName`
- **With coverage**: `make [local] cover`

# Documentation

## Documentation Generation

The project uses a documentation system that combines static headers with dynamically generated content from tests.

### How It Works

1. **Static headers** are defined in `pkg/yqlib/doc/operators/headers/*.md`
2. **Dynamic content** is generated from test scenarios in `*_test.go` files
3. **Generated docs** are created in `pkg/yqlib/doc/operators/*.md` by concatenating headers with test-generated content
4. **Documentation is synced** to the gitbook branch for the website

### Updating Operator Documentation

#### For Test-Generated Documentation

Most operator documentation is generated from tests. To update:

1. **Find the test file** (e.g., `operator_add_test.go`)
2. **Update test scenarios** - each `expressionScenario` with `skipDoc: false` becomes documentation
3. **Run the test** to regenerate docs:
   ```bash
   cd pkg/yqlib
   go test -run TestAddOperatorScenarios
   ```
4. **Verify the generated documentation** in `pkg/yqlib/doc/operators/add.md`

#### For Header-Only Documentation

If documentation exists only in `headers/*.md` files, update the header file directly (e.g., `pkg/yqlib/doc/operators/headers/add.md`).

### Updating Static Documentation

For documentation not in the master branch:

1. **Check the gitbook branch** for additional pages
2. **Update the `*.md` files** directly

### Documentation Best Practices

- **Write clear, concise examples** in test scenarios
- **Use meaningful variable names** in examples
- **Include edge cases** and error conditions
- **Test your documentation changes** by running the specific test
- **Verify generated output** matches expectations

# Troubleshooting

## Common Setup Issues

### Docker/Podman Issues
- **Problem**: `make` commands fail with Docker errors
- **Solution**: Ensure Docker or Podman is running and accessible
- **Alternative**: Use `make local <command>` to run in containers

### Go Version Issues
- **Problem**: Build fails with Go version errors
- **Solution**: Ensure you have Go 1.24.0 or later installed
- **Check**: Run `go version` to verify

### Vendor Dependencies
- **Problem**: `make vendor` fails or dependencies are outdated
- **Solution**: 
  ```bash
  go mod tidy
  make [local] vendor
  ```

### Linting Failures
- **Problem**: `make check` fails with linting errors
- **Solution**: 
  ```bash
  make [local] format  # Auto-fix formatting
  # Manually fix remaining linting issues
  make [local] check   # Verify fixes
  ```

### Test Failures
- **Problem**: Tests fail locally but pass in CI
- **Solution**: 
  ```bash
  make [local] test    # Run in Docker container
  ```

- **Problem**: Tests fail with a VCS error:
  ```bash
  error obtaining VCS status: exit status 128
  Use -buildvcs=false to disable VCS stamping.
  ```
- **Solution**:
  Git security mechanisms prevent Golang from detecting the Git details inside
  the container; either build with the `local` option, or pass GOFLAGS to
  disable Golang buildvcs behaviour.
  ```bash
  make local test
  # OR
  make test GOFLAGS='-buildvcs=true'
  ```

### Documentation Generation Issues
- **Problem**: Generated docs don't update after test changes
- **Solution**: 
  ```bash
  cd pkg/yqlib
  go test -run TestSpecificOperatorScenarios
  # Check if generated file updated in pkg/yqlib/doc/
  ```

## Getting Help

- **Check existing issues**: Search GitHub issues for similar problems
- **Create an issue**: If you can't find a solution, create a detailed issue
- **Ask questions**: Use GitHub Discussions for general questions
- **Join the community**: Check the project's community channels