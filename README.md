# decal

`decal` generates one file from a reusable, single-file template. Run it in the
directory that should receive the file, pick a category and a template, answer
the template's form if it has one, and the file is rendered and written there.

## Install

```sh
go install github.com/xrzks/decal@latest
```

Requires Go 1.27 or newer.

## Usage

```text
decal [options]
```

Templates live in `<root>/<category>/<template>`: YAML front matter (output
filename, form fields) followed by a Go `text/template` body. decal never
overwrites an existing file.

## Options

| Flag                  | Alias | Description                                                                      |
| --------------------- | ----- | -------------------------------------------------------------------------------- |
| `--config-dir <path>` |       | template root directory (default: `$XDG_CONFIG_HOME/decal` or `~/.config/decal`) |
| `--help`              | `-h`  | show help                                                                        |
| `--version`           | `-v`  | print the version                                                                |

## Examples

```sh
# create a file in the current directory from a picked template
cd ~/src/new-project && decal

# try the bundled example templates
decal --config-dir ./examples/templates

# answer the prompts from a script, one line each
printf '2\n1\nmyservice\n\n\n\n\n' |
  TERM=dumb decal --config-dir ./examples/templates
```

## Documentation

- [Templates](docs/templates.md): template root, front matter, fields,
  rendering
- [Scripting](docs/scripting.md): non-interactive use, exit status
- [Smoke test](docs/smoke-test.md): manual check of the terminal UI

## Development

```sh
just check    # golangci-lint (with gofmt and go vet), go test -race
just build    # bin/decal, stamped with git describe
```

## License

MIT. See [LICENSE](LICENSE).
