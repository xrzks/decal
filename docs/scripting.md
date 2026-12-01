# Scripting

## Non-interactive use

The prompts are drawn on stderr, so stdout carries only the `Created <path>`
line. They need a terminal on stdin and stderr; otherwise `decal` stops with an
error instead of stalling, and suggests setting `TERM=dumb`. In that mode
[Huh](https://github.com/charmbracelet/huh) answers one line per prompt from
stdin, which makes the command scriptable:

```sh
printf '2\n1\nmyservice\n\n\n\n\n' |
  TERM=dumb decal --config-dir ./examples/templates
```

That answers the category (`2`, service), the template (`1`), and the service
name (`myservice`), then takes the defaults for the remaining four fields.
Unlike the full-screen prompts, this mode still asks for a category or template
that is the only choice, so scripted answers keep their positions when a second
one is added. Prompt text is plain, without colour codes.

Each answer is one line. Selects take the option number. A multiselect prompt
takes one option number per line, each toggling that option, until `0` or a
blank line confirms the current selection. A blank line takes the field's
default everywhere, so a blank first answer to a multiselect keeps its default
selection. Input is validated as it is read: an end-of-input before the last
prompt answers it cancels the run, and an answer line longer than 64 KiB is
rejected rather than silently replaced by the default.

## Exit status

| Status | Meaning                                                                  |
| ------ | ------------------------------------------------------------------------ |
| `0`    | The file was created, or `--help`/`--version` was printed.               |
| `1`    | An error: usage, configuration, metadata, rendering, or the destination. |
| `130`  | A prompt was cancelled (`ctrl+c`, or input ended early). No file exists. |

Prompts, warnings, errors and the cancellation notice go to stderr; only the
`Created <path>` line goes to stdout.
