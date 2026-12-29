package archivename

import (
	"strings"
	"testing"
)

func sampleData() Data {
	return Data{
		ProjectName: "my-service",
		Module:      "example-com-acme-api-177b8c",
		ModuleSlug:  "example-com-acme-api-177b8c",
		ModulePath:  "example.com/acme/api",
		Version:     "1.2.3",
		Os:          "linux",
		OS:          "linux",
		Arch:        "amd64",
		Format:      "tar.gz",
		Commit:      "abcdef123456",
		Branch:      "main",
		GoVersion:   "go1.22.0",
		BuildTime:   "2026-12-29T07:00:00Z",
	}
}

func TestRenderDefaultName(t *testing.T) {
	n := New("")
	name, err := n.Render(sampleData(), "my-service_1.2.3_linux_amd64")
	if err != nil {
		t.Fatal(err)
	}
	if name != "my-service_1.2.3_linux_amd64.tar.gz" {
		t.Fatalf("unexpected name: %q", name)
	}
}

func TestRenderTemplateFields(t *testing.T) {
	n := New("{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}-{{ .ModulePath }}-{{ .Commit }}-{{ .Branch }}-{{ .GoVersion }}-{{ .Module }}-{{ .ModuleSlug }}-{{ .OS }}")
	data := sampleData()
	data.ModulePath = strings.ReplaceAll(data.ModulePath, "/", "-")
	data.GoVersion = strings.ReplaceAll(data.GoVersion, ".", "-")
	name, err := n.Render(data, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "my-service_1.2.3_linux_amd64-example.com-acme-api-abcdef123456-main-go1-22-0-example-com-acme-api-177b8c-example-com-acme-api-177b8c-linux.tar.gz"
	if name != want {
		t.Fatalf("unexpected name: got %q, want %q", name, want)
	}
}

func TestRenderFormatPlaceholder(t *testing.T) {
	n := New("{{ .ProjectName }}.{{ .Format }}")
	data := sampleData()
	data.Format = "zip"
	name, err := n.Render(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if name != "my-service.zip" {
		t.Fatalf("unexpected name: %q", name)
	}
}

func TestRenderRejectsUnsafeAndDuplicateNames(t *testing.T) {
	data := sampleData()
	cases := []struct {
		name   string
		tmpl   string
		change func(*Data)
	}{
		{name: "empty output", tmpl: "{{ if .ProjectName }}{{ .ProjectName }}{{ end }}", change: func(d *Data) { d.ProjectName = "" }},
		{name: "path traversal", tmpl: "../evil"},
		{name: "subdirectory", tmpl: "sub/archive"},
		{name: "windows invalid char", tmpl: "app:bad"},
		{name: "trailing dot", tmpl: "app."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := data
			if tc.change != nil {
				tc.change(&d)
			}
			if _, err := New(tc.tmpl).Render(d, ""); err == nil {
				t.Fatalf("expected error for %q", tc.tmpl)
			}
		})
	}

	n := New("{{ .ProjectName }}")
	if _, err := n.Render(data, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Render(data, ""); err == nil {
		t.Fatal("expected duplicate archive name error")
	}
}

func TestRenderTemplateFunctions(t *testing.T) {
	n := New(`{{ lower .ProjectName }}_{{ replace "/" "-" .ModulePath }}_{{ upper .Arch }}_{{ trim " v1 " }}`)
	data := sampleData()
	name, err := n.Render(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if name != "my-service_example.com-acme-api_AMD64_v1.tar.gz" {
		t.Fatalf("unexpected name: %q", name)
	}
}

func TestRenderTemplateBuildVariables(t *testing.T) {
	data := sampleData()
	data.Vars = map[string]string{
		"project.name":    "my-service",
		"project.version": "1.2.3",
		"module.name":     "my-service",
		"git.commit":      "abcdef123456",
		"git.branch":      "main",
		"build.goos":      "linux",
		"build.goarch":    "amd64",
		"go.version":      "go1.22.0",
		"build.time":      "2026-12-29T07-00-00Z",
		"deploy.channel":  "stable",
	}
	n := New("${project.name}_${project.version}_${build.goos}_${build.goarch}_${git.commit}_${git.branch}_${go.version}_${build.time}_${deploy.channel}")
	name, err := n.Render(data, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "my-service_1.2.3_linux_amd64_abcdef123456_main_go1.22.0_2026-12-29T07-00-00Z_stable.tar.gz"
	if name != want {
		t.Fatalf("unexpected name: got %q, want %q", name, want)
	}
}

func TestRenderTemplateUnresolvedVariable(t *testing.T) {
	_, err := New("${missing.key}").Render(sampleData(), "")
	if err == nil || !strings.Contains(err.Error(), `unresolved variable "missing.key"`) {
		t.Fatalf("expected unresolved variable error, got %v", err)
	}
}

func TestRenderTemplateMixedVarsAndGoTemplate(t *testing.T) {
	data := sampleData()
	data.Vars = map[string]string{"deploy.channel": "stable"}
	n := New(`{{ lower .ProjectName }}_{{ index .Vars "deploy.channel" }}`)
	name, err := n.Render(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if name != "my-service_stable.tar.gz" {
		t.Fatalf("unexpected name: %q", name)
	}
}

func TestValidateTemplate(t *testing.T) {
	if err := ValidateTemplate("{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTemplate(`{{ replace "/" "-" .ModulePath }}`); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTemplate("${project.name}_${project.version}_${build.goos}_${build.goarch}"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTemplate("{{ .ProjectName "); err == nil {
		t.Fatal("expected syntax error")
	}
	if err := ValidateTemplate("{{ .UnknownField }}"); err == nil {
		t.Fatal("expected unknown field error")
	}
}
