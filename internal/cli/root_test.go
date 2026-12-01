package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/huh/v2"

	"github.com/xrzks/decal/internal/catalog"
)

type fakePrompter struct {
	categoryName string
	templateName string
	answers      map[string]any
	err          error
	errAt        string

	categoryCalls int
	templateCalls int
	formCalls     int
	// checkErr is what the form's output-name check said about answers.
	checkErr error
}

func (f *fakePrompter) fail(stage string) error {
	if f.errAt == stage {
		return f.err
	}
	return nil
}

func (f *fakePrompter) ChooseCategory(_ context.Context, categories []catalog.Category) (catalog.Category, error) {
	f.categoryCalls++
	if err := f.fail("category"); err != nil {
		return catalog.Category{}, err
	}
	for _, category := range categories {
		if category.Name == f.categoryName {
			return category, nil
		}
	}
	return catalog.Category{}, errors.New("category not found")
}

func (f *fakePrompter) ChooseTemplate(_ context.Context, templates []*catalog.Template) (*catalog.Template, error) {
	f.templateCalls++
	if err := f.fail("template"); err != nil {
		return nil, err
	}
	for _, template := range templates {
		if template.Name == f.templateName {
			return template, nil
		}
	}
	return nil, errors.New("template not found")
}

func (f *fakePrompter) Form(_ context.Context, _ *catalog.Template, checkOutput func(map[string]any) error) (map[string]any, error) {
	f.formCalls++
	if err := f.fail("form"); err != nil {
		return nil, err
	}
	answers := make(map[string]any, len(f.answers))
	for key, value := range f.answers {
		answers[key] = value
	}
	f.checkErr = checkOutput(answers)
	return answers, nil
}

func newRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	return root
}

func addTemplate(t *testing.T, root, category, file, content string) {
	t.Helper()
	dir := filepath.Join(root, category)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
		t.Fatalf("write template: %v", err)
	}
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestRunWithoutForm(t *testing.T) {
	root := newRoot(t)
	addTemplate(t, root, "notes", "meeting.md", "---\nname: Meeting notes\noutput: meeting-notes.md\n---\n# Notes\n")

	dir := t.TempDir()
	out := &strings.Builder{}
	prompter := &fakePrompter{categoryName: "notes", templateName: "Meeting notes"}

	if err := Run(context.Background(), root, prompter, dir, out, io.Discard); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if prompter.formCalls != 0 {
		t.Fatalf("form was shown %d times, want 0", prompter.formCalls)
	}

	path := filepath.Join(dir, "meeting-notes.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if string(data) != "# Notes\n" {
		t.Fatalf("content = %q, want the body without front matter", data)
	}
	if !strings.Contains(out.String(), path) {
		t.Fatalf("output = %q, want it to report %s", out.String(), path)
	}
}

func TestRunWithForm(t *testing.T) {
	root := newRoot(t)
	addTemplate(t, root, "service", "service.tmpl", `---
name: Service
output: "{{ .name }}{{ if .docker }}.docker{{ end }}.{{ .kind }}"
fields:
  - key: name
    type: input
    required: true
  - key: kind
    type: select
    options:
      - value: go
      - value: rust
  - key: features
    type: multiselect
    options:
      - value: metrics
      - value: logs
  - key: docker
    type: confirm
---
package {{ .name }}
{{ range .features }}feature {{ . }}
{{ end }}{{ if .docker }}docker
{{ end }}`)

	dir := t.TempDir()
	prompter := &fakePrompter{
		categoryName: "service",
		templateName: "Service",
		answers: map[string]any{
			"name":     "api",
			"kind":     "go",
			"features": []string{"metrics", "logs"},
			"docker":   true,
		},
	}

	if err := Run(context.Background(), root, prompter, dir, &strings.Builder{}, io.Discard); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if prompter.formCalls != 1 {
		t.Fatalf("form was shown %d times, want 1", prompter.formCalls)
	}

	path := filepath.Join(dir, "api.docker.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	want := "package api\nfeature metrics\nfeature logs\ndocker\n"
	if string(data) != want {
		t.Fatalf("content = %q, want %q", data, want)
	}
}

func TestRunCancellationLeavesNoFile(t *testing.T) {
	for _, stage := range []string{"category", "template", "form"} {
		t.Run(stage, func(t *testing.T) {
			root := newRoot(t)
			addTemplate(t, root, "docs", "a.md", "---\noutput: a.md\nfields:\n  - key: x\n    type: input\n---\nbody\n")

			dir := t.TempDir()
			prompter := &fakePrompter{
				categoryName: "docs",
				templateName: "a.md",
				errAt:        stage,
				err:          ErrCancelled,
			}

			err := Run(context.Background(), root, prompter, dir, &strings.Builder{}, io.Discard)
			if !errors.Is(err, ErrCancelled) {
				t.Fatalf("err = %v, want ErrCancelled", err)
			}
			if names := listDir(t, dir); len(names) != 0 {
				t.Fatalf("cancellation left files behind: %v", names)
			}
		})
	}
}

func TestRunRejectsMalformedMetadataBeforePrompting(t *testing.T) {
	sources := map[string]string{
		"missing output":   "---\nname: Broken\n---\nbody\n",
		"undeclared field": "---\nname: Broken\noutput: a.md\nfields:\n  - key: name\n    type: input\n---\n{{ .nmae }}\n", //nolint:misspell // deliberate typo
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			root := newRoot(t)
			addTemplate(t, root, "docs", "a.md", source)

			var stderr strings.Builder
			prompter := &fakePrompter{categoryName: "docs", templateName: "Broken"}
			err := Run(context.Background(), root, prompter, t.TempDir(), &strings.Builder{}, &stderr)
			if err == nil || !strings.Contains(err.Error(), "no usable templates") {
				t.Fatalf("err = %v, want a no-usable-templates error", err)
			}
			if want := "warning: skipped template " + filepath.Join(root, "docs", "a.md"); !strings.Contains(stderr.String(), want) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), want)
			}
			if prompter.categoryCalls != 0 {
				t.Fatalf("category prompt was shown %d times, want 0", prompter.categoryCalls)
			}
		})
	}
}

func TestRunSkipsBrokenTemplatesWithAWarning(t *testing.T) {
	root := newRoot(t)
	addTemplate(t, root, "docs", "a.md", "---\noutput: a.md\n---\nbody\n")
	addTemplate(t, root, "other", "broken.md", "---\nname: Broken\n---\nbody\n")

	dir := t.TempDir()
	var stderr strings.Builder
	prompter := &fakePrompter{categoryName: "docs", templateName: "a.md"}
	if err := Run(context.Background(), root, prompter, dir, &strings.Builder{}, &stderr); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(stderr.String(), "warning: skipped template "+filepath.Join(root, "other", "broken.md")) {
		t.Fatalf("stderr = %q, want a warning naming the broken template", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "a.md")); err != nil {
		t.Fatalf("output: %v", err)
	}
}

func TestRunReportsEmptyConfiguration(t *testing.T) {
	root := newRoot(t)
	prompter := &fakePrompter{}
	err := Run(context.Background(), root, prompter, t.TempDir(), &strings.Builder{}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "no templates found") {
		t.Fatalf("err = %v, want a no-templates error", err)
	}
	if prompter.categoryCalls != 0 {
		t.Fatalf("category prompt was shown %d times, want 0", prompter.categoryCalls)
	}
}

func TestRunRefusesExistingDestination(t *testing.T) {
	root := newRoot(t)
	addTemplate(t, root, "docs", "a.md", "---\noutput: a.md\nfields:\n  - key: x\n    type: input\n---\nnew content\n")

	dir := t.TempDir()
	path := filepath.Join(dir, "a.md")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	prompter := &fakePrompter{categoryName: "docs", templateName: "a.md"}
	err := Run(context.Background(), root, prompter, dir, &strings.Builder{}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "destination already exists") {
		t.Fatalf("err = %v, want a destination error", err)
	}
	// The name does not depend on the answers, so the form is not wasted.
	if prompter.formCalls != 0 {
		t.Fatalf("form was shown %d times, want 0", prompter.formCalls)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read: %v", readErr)
	}
	if string(data) != "original" {
		t.Fatalf("existing file was modified: %q", data)
	}
}

func TestRunChecksDynamicOutputNameInForm(t *testing.T) {
	const template = "---\noutput: \"{{ .name }}.md\"\nfields:\n  - key: name\n    type: input\n---\nbody\n"
	tests := []struct {
		name string
		want string
	}{
		{name: "taken", want: "taken.md already exists here"},
		{name: "a/b", want: "path separators"},
		{name: "free", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newRoot(t)
			addTemplate(t, root, "docs", "a.md", template)
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "taken.md"), []byte("original"), 0o644); err != nil {
				t.Fatalf("seed: %v", err)
			}

			prompter := &fakePrompter{categoryName: "docs", templateName: "a.md", answers: map[string]any{"name": tt.name}}
			_ = Run(context.Background(), root, prompter, dir, &strings.Builder{}, io.Discard)
			if tt.want == "" {
				if prompter.checkErr != nil {
					t.Fatalf("check = %v, want nil", prompter.checkErr)
				}
				return
			}
			if prompter.checkErr == nil || !strings.Contains(prompter.checkErr.Error(), tt.want) {
				t.Fatalf("check = %v, want it to contain %q", prompter.checkErr, tt.want)
			}
		})
	}
}

func TestRunRejectsUnsafeRenderedOutput(t *testing.T) {
	root := newRoot(t)
	addTemplate(t, root, "docs", "a.md", "---\noutput: \"../escape.md\"\n---\nbody\n")

	dir := filepath.Join(t.TempDir(), "work")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	prompter := &fakePrompter{categoryName: "docs", templateName: "a.md"}
	err := Run(context.Background(), root, prompter, dir, &strings.Builder{}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "path separators") {
		t.Fatalf("err = %v, want a path separator error", err)
	}
	if names := listDir(t, dir); len(names) != 0 {
		t.Fatalf("unsafe output created files: %v", names)
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(dir), "escape.md")); statErr == nil {
		t.Fatal("a file was created outside the working directory")
	}
}

func TestRunRenderErrorsCreateNothing(t *testing.T) {
	// Undeclared fields are rejected on load; a field of a string is not.
	const fields = "fields:\n  - key: x\n    type: input\n"
	tests := map[string]string{
		"body":   "---\noutput: a.md\n" + fields + "---\n{{ .x.missing }}\n",
		"output": "---\noutput: \"{{ .x.missing }}.md\"\n" + fields + "---\nbody\n",
	}
	for part, source := range tests {
		t.Run(part, func(t *testing.T) {
			root := newRoot(t)
			addTemplate(t, root, "docs", "a.md", source)
			dir := t.TempDir()

			prompter := &fakePrompter{categoryName: "docs", templateName: "a.md", answers: map[string]any{"x": "a"}}
			err := Run(context.Background(), root, prompter, dir, &strings.Builder{}, io.Discard)
			if err == nil || !strings.Contains(err.Error(), part) || !strings.Contains(err.Error(), "failed to execute") {
				t.Fatalf("err = %v, want it to name the %s", err, part)
			}
			if names := listDir(t, dir); len(names) != 0 {
				t.Fatalf("render error left files behind: %v", names)
			}
		})
	}
}

func TestRunExampleServiceTemplate(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "templates")
	dir := t.TempDir()
	prompter := &fakePrompter{
		categoryName: "service",
		templateName: "Go service skeleton",
		answers: map[string]any{
			"name":        "myservice",
			"description": "Myservice serves things.",
			"license":     "mit",
			"features":    []string{"logging", "health"},
			"dockerfile":  false,
		},
	}

	if err := Run(context.Background(), root, prompter, dir, &strings.Builder{}, io.Discard); err != nil {
		t.Fatalf("Run: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "myservice.go"))
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	body := string(data)
	for _, want := range []string{
		"// Licensed under the MIT License.",
		"package main",
		"log/slog",
		"slog.Info(\"starting myservice\")",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("output is missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Dockerfile") {
		t.Fatalf("dockerfile=false still rendered the Docker note:\n%s", body)
	}
	if strings.Contains(body, "Wait for SIGINT") {
		t.Fatalf("shutdown was not selected but rendered:\n%s", body)
	}
}

func TestExampleServiceTemplateIsFormattedGo(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "templates")
	featureSets := [][]string{{}, {"logging"}, {"logging", "shutdown", "health"}}
	for _, license := range []string{"apache", "mit", "none"} {
		for _, features := range featureSets {
			for _, dockerfile := range []bool{true, false} {
				name := fmt.Sprintf("%s/%v/%t", license, features, dockerfile)
				t.Run(name, func(t *testing.T) {
					dir := t.TempDir()
					prompter := &fakePrompter{
						categoryName: "service",
						templateName: "Go service skeleton",
						answers: map[string]any{
							"name":        "myservice",
							"description": "Myservice serves things.",
							"license":     license,
							"features":    features,
							"dockerfile":  dockerfile,
						},
					}
					if err := Run(context.Background(), root, prompter, dir, &strings.Builder{}, io.Discard); err != nil {
						t.Fatalf("Run: %v", err)
					}
					data, err := os.ReadFile(filepath.Join(dir, "myservice.go"))
					if err != nil {
						t.Fatalf("read output: %v", err)
					}
					formatted, err := format.Source(data)
					if err != nil {
						t.Fatalf("output is not valid Go: %v\n%s", err, data)
					}
					if string(formatted) != string(data) {
						t.Fatalf("output is not gofmt-clean:\n%s", data)
					}
				})
			}
		}
	}
}

// run executes the command with captured output, as main would.
func run(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, diagnostics bytes.Buffer
	cmd := New("test")
	cmd.Writer, cmd.ErrWriter, cmd.Reader = &out, &diagnostics, strings.NewReader("")
	err = cmd.Run(context.Background(), append([]string{"decal"}, args...))
	return out.String(), diagnostics.String(), err
}

func TestHelp(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		t.Run(flag, func(t *testing.T) {
			out, diagnostics, err := run(t, flag)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"decal", "generate a file from a reusable template", "--config-dir", "--help", "--version"} {
				if !strings.Contains(out, want) {
					t.Errorf("help missing %q: %s", want, out)
				}
			}
			if diagnostics != "" {
				t.Fatalf("unexpected diagnostics: %s", diagnostics)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	out, diagnostics, err := run(t, "--version")
	if err != nil {
		t.Fatal(err)
	}
	if want := "decal version test\n"; out != want {
		t.Fatalf("--version printed %q, want %q", out, want)
	}
	if diagnostics != "" {
		t.Fatalf("unexpected diagnostics: %s", diagnostics)
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{"--bogus"}, {"extra"}, {"--config-dir"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			out, diagnostics, err := run(t, args...)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), "see decal --help") {
				t.Fatalf("error does not point at --help: %v", err)
			}
			// main prints the returned error; nothing else may be printed.
			if out != "" || diagnostics != "" {
				t.Fatalf("returned error should be reported only by main: stdout=%q stderr=%q", out, diagnostics)
			}
		})
	}
}

func TestRequiredValidators(t *testing.T) {
	requiredInput := catalog.Field{Key: "name", Type: catalog.FieldInput, Required: true}
	if err := requiredString(requiredInput, false)("   "); err == nil {
		t.Fatal("required input accepted a blank value")
	}
	if err := requiredString(catalog.Field{Key: "name"}, false)(""); err != nil {
		t.Fatalf("optional input rejected an empty value: %v", err)
	}

	defaulted := catalog.Field{Key: "name", Type: catalog.FieldInput, Required: true, Default: "myservice"}
	if err := requiredString(defaulted, false)(""); err == nil {
		t.Fatal("full-screen required input accepted a blank value with a default")
	}
	if err := requiredString(defaulted, true)(""); err != nil {
		t.Fatalf("accessible required input rejected a blank value that falls back to its default: %v", err)
	}
	blankDefault := catalog.Field{Key: "name", Type: catalog.FieldInput, Required: true, Default: "  "}
	if err := requiredString(blankDefault, true)(""); err == nil {
		t.Fatal("accessible required input accepted a blank line whose default is also blank")
	}

	validateSelection := requiredSelection(catalog.Field{Key: "features", Type: catalog.FieldMultiSelect, Required: true})
	if err := validateSelection(nil); err == nil {
		t.Fatal("required multiselect accepted no selection")
	}
	if err := validateSelection([]string{"logs"}); err != nil {
		t.Fatalf("required multiselect rejected a selection: %v", err)
	}
	if err := requiredSelection(catalog.Field{Key: "features"})(nil); err != nil {
		t.Fatalf("optional multiselect rejected no selection: %v", err)
	}
}

func TestPromptErrorMapsCancellation(t *testing.T) {
	if err := promptError("form", huh.ErrUserAborted); !errors.Is(err, ErrCancelled) {
		t.Fatalf("promptError(abort) = %v, want ErrCancelled", err)
	}
	other := errors.New("boom")
	if err := promptError("form", other); errors.Is(err, ErrCancelled) || !errors.Is(err, other) {
		t.Fatalf("promptError(other) = %v, want the original error", err)
	}
}
