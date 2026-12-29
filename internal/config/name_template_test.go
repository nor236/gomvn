package config

import "testing"

func TestValidateNameTemplate(t *testing.T) {
	c := Defaults()
	c.Package.NameTemplate = "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
	if err := c.Validate(); err != nil {
		t.Fatalf("valid template rejected: %v", err)
	}

	for _, tmpl := range []string{"{{ .ProjectName ", "{{ .UnknownField }}"} {
		c := Defaults()
		c.Package.NameTemplate = tmpl
		if err := c.Validate(); err == nil {
			t.Fatalf("expected error for template %q", tmpl)
		}
	}
}
