# Templates

Categories and templates are discovered from your template root and presented
with [Charmbracelet Huh](https://github.com/charmbracelet/huh) select prompts; a
category or template that is the only choice is picked without asking. The
template's form (if any) follows, then the output filename and body are rendered
with Go's [`text/template`](https://pkg.go.dev/text/template).

## Template root

The template root is, in order of precedence:

1. `--config-dir <path>`
2. `$XDG_CONFIG_HOME/decal`, when `XDG_CONFIG_HOME` is an absolute path
3. `~/.config/decal`

Inside the root, immediate child directories are categories and regular files
directly inside a category are templates:

```text
~/.config/decal/
├── notes/
│   └── meeting-notes.md
└── service/
    └── go-service.tmpl
```

Discovery is not recursive. Symlinked categories and templates are followed, so
a root managed with GNU stow or a similar tool works. Dot-prefixed directories
and files are ignored, so `.git` or `.DS_Store` entries never break discovery.
Categories and templates are listed sorted by display name, with the filename as
a tie-breaker.

One broken entry does not hide the rest. An unreadable or malformed template, an
unreadable category, or a dangling symlink is left out with a
`warning: skipped …` line on stderr naming the path and the problem, and the
remaining templates are offered as usual. A category without templates is left
out silently. The command stops before any prompt only when the root is missing
or unreadable, or when no usable template is left.

Try the bundled examples without touching your own configuration:

```sh
decal --config-dir ./examples/templates
```

## Authoring a template

A template is a UTF-8 text file that starts with YAML front matter delimited by
`---` lines, followed by the file body. The front matter is metadata only and is
never written to the output.

```markdown
---
name: Meeting notes
output: meeting-notes.md
---

# Meeting notes
```

### Front matter reference

| Key      | Required | Meaning                                                        |
| -------- | -------- | -------------------------------------------------------------- |
| `name`   | no       | Display name in the template prompt. Defaults to the filename. |
| `output` | yes      | Output filename. May contain template expressions.             |
| `fields` | no       | Ordered list of form fields. Omitted or empty skips the form.  |

Unknown keys are rejected, so typos fail loudly instead of being ignored.

### Fields

Each field entry has:

| Key        | Required                   | Meaning                                                                                                         |
| ---------- | -------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `key`      | yes                        | Unique name used as `{{ .key }}`: letters, digits and `_`, not starting with a digit.                           |
| `type`     | yes                        | `input`, `text`, `select`, `multiselect`, or `confirm`.                                                         |
| `label`    | no                         | Prompt label. Defaults to the key.                                                                              |
| `default`  | no                         | Typed initial answer; must match the field type and its options.                                                |
| `required` | no                         | Reject blank input/text and empty selections. Not valid on `confirm`.                                           |
| `options`  | for `select`/`multiselect` | Ordered `{label, value}` choices. Values must be unique and non-empty; a missing label falls back to the value. |

Field types map to Huh controls:

| Type          | Huh control | Answer type in templates    |
| ------------- | ----------- | --------------------------- |
| `input`       | Input       | `string`                    |
| `text`        | Text        | `string`                    |
| `select`      | Select      | `string` (one option value) |
| `multiselect` | MultiSelect | `[]string` (option values)  |
| `confirm`     | Confirm     | `bool`                      |

`false` is a real answer for `confirm`, so `required` is rejected instead of
being interpreted as consent. Metadata is validated in full before the form is
shown: invalid or duplicate keys, unsupported types, options on non-choice
fields, duplicate or empty option values, incompatible defaults, defaults
outside the declared options, template syntax errors in `output` or the body,
and references to undeclared fields (`{{ .nmae }}` when the field is `name`) all
fail early.

A complete example:

```yaml
---
name: Go service skeleton
output: "{{ .name }}.go"
fields:
  - key: name
    type: input
    label: Package name
    required: true
    default: myservice
  - key: description
    type: text
    required: true
  - key: license
    type: select
    default: apache
    options:
      - label: Apache 2.0
        value: apache
      - label: MIT
        value: mit
  - key: features
    type: multiselect
    default: [logging]
    options:
      - label: Structured logging
        value: logging
      - label: Health endpoint
        value: health
  - key: dockerfile
    type: confirm
    default: true
---
package {{ .name }}
```

See `examples/templates/notes/meeting-notes.md` for a template without a form
and `examples/templates/service/go-service.tmpl` for a form-driven template with
a templated filename, conditionals, loops, and typed answers.

## Rendering

Both `output` and the body are executed as Go `text/template` templates with the
same map of typed answers, keyed by field key. Variables, `if`, `else`, `range`,
`with`, `printf`, and the other built-in functions are available. `{{ .name }}`
is the `name` field's answer; `{{ range .features }}` walks a multiselect
answer.

There are no custom functions, shell commands, or hooks. Both parts are parsed
when templates are discovered, before any prompt, and every `{{ .key }}` and
`{{ $.key }}` is checked against the declared fields there, with the line and
column of a misspelled one. Inside `range` and `with`, and in `define`d
templates, the dot is something other than the answers, so those uses are
checked when rendering instead: an undefined key is an error
(`missingkey=error`), never silently empty. Both parts are rendered entirely
before the destination file is touched. Errors name whether they came from the
metadata, the output filename, or the body.
