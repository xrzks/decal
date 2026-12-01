# Manual terminal smoke test

The tests drive the workflow through a fake prompter; this checks the real
terminal UI.

Build the binary and work in a scratch directory with the bundled templates:

```sh
go build -o /tmp/decal .
mkdir -p /tmp/decal-smoke && cd /tmp/decal-smoke
/tmp/decal --config-dir /path/to/decal/examples/templates
```

1. **Selection:** the category prompt lists `notes` and `service`. Navigate with
   the arrow keys or `j`/`k` and press `enter` on `notes`. `Meeting notes` is
   the category's only template, so it is picked without a prompt. No form
   appears; `meeting-notes.md` is created and its path is printed. Check that
   the file exists and does not contain `---` front matter.
2. **Form navigation:** run again and choose `service`. The form shows one field
   per screen, so press `enter` to advance to the next. Fill the input (try
   submitting it empty first to see the required error), submit the multiline
   text with `enter` (`alt+enter` or `ctrl+j` inserts a newline), change the
   select with `enter`, toggle multiselect options with `space` and confirm with
   `enter`, and answer the confirm with `y`/`n` or `enter`. The file is named
   from the `name` answer and contains the rendered body.
3. **Cancellation:** run again and press `ctrl+c` at the category prompt, then
   again inside the form. Each time the command prints
   `Cancelled. No file was created.` and `echo $?` shows `130`; `ls -A` shows
   nothing new.
4. **Conflict:** with `meeting-notes.md` already present, run the notes template
   again. The command reports `destination already exists` before any form, and
   the file is untouched. Then run the service template and accept the name
   `myservice` again: the name field shows `myservice.go already exists here`
   and does not advance until the name is changed.
