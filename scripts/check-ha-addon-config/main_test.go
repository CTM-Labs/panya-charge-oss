package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validManifestYAML() string {
	return `name: "Panya Charge OSS"
version: "0.4.1"
slug: panya_charge_oss
description: "Test app"
arch:
  - aarch64
options:
  message: "hello"
  count: 1
  ratio: 0.5
  enabled: true
  mode: "info"
  optional_text: ""
schema:
  message: str
  count: int(0,10)
  ratio: float(0,)
  enabled: bool
  mode: "list(debug|info)"
  optional_text: "str?"
`
}

func TestActualAddOnManifestIsValid(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "ha-addon", "config.yaml"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if issues := checkManifest(data); len(issues) > 0 {
		t.Fatalf("manifest should be valid, got:\n%s", strings.Join(issues, "\n"))
	}
}

func TestValidManifestSchemaTypes(t *testing.T) {
	manifest := `name: "App"
version: "1.0.0"
slug: app
description: "Test"
arch:
  - amd64
schema:
  flag: bool
  mail: email
  homepage: url
  numbered: port
  text: str
  bounded_text: str(2,10)
  optional_text: str?
  count: int
  bounded_int: int(-5,100)
  unbounded_int_min: int(0,)
  unbounded_int_max: int(,100)
  ratio: float(0,)
  bounded_float: float(-1.5,2.5)
  optional_float: float?
  password_value: password(8,64)
  regex_value: match(^[a-z]+$)
  choice: "list(a|b|c)"
  serial: device(subsystem=tty)
`
	if issues := checkManifest([]byte(manifest)); len(issues) > 0 {
		t.Fatalf("valid schema rejected:\n%s", strings.Join(issues, "\n"))
	}
}

func TestInvalidSchemaEntries(t *testing.T) {
	cases := []struct {
		name   string
		schema string
	}{
		{"question mark max on float", `tariff: "float(0,?)"`},
		{"question mark max on int", `amps: "int(0,?)"`},
		{"invalid bound", `amps: int(abc,10)`},
		{"unknown type", `value: integer`},
		{"missing comma range", `ratio: float(0)`},
		{"empty type", `value: ""`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifest := `name: "App"
version: "1.0.0"
slug: app
description: "Test"
arch:
  - amd64
schema:
  ` + tc.schema + "\n"
			if issues := checkManifest([]byte(manifest)); len(issues) == 0 {
				t.Fatalf("invalid schema entry %q was accepted", tc.schema)
			}
		})
	}
}

func TestMissingRequiredManifestFields(t *testing.T) {
	manifest := `name: "App"
version: "1.0.0"
slug: app
description: "Test"
`
	issues := checkManifest([]byte(manifest))
	if len(issues) == 0 {
		t.Fatal("manifest without arch should be rejected")
	}
	if !containsIssue(issues, "arch") {
		t.Fatalf("expected missing arch error, got:\n%s", strings.Join(issues, "\n"))
	}
}

func TestOptionDefaultsMustMatchSchema(t *testing.T) {
	cases := []struct {
		name    string
		options string
		want    string
	}{
		{"wrong int type", `count: "not-a-number"`, "count"},
		{"int out of range", `count: 11`, "count"},
		{"float wrong type", `ratio: "high"`, "ratio"},
		{"negative float", `ratio: -0.1`, "ratio"},
		{"bool wrong type", `enabled: "true"`, "enabled"},
		{"list value not allowed", `mode: "warning"`, "mode"},
		{"string over max length", `text: "toolong"`, "text"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifest := `name: "App"
version: "1.0.0"
slug: app
description: "Test"
arch:
  - amd64
options:
  ` + tc.options + `
schema:
  count: int(0,10)
  ratio: float(0,)
  enabled: bool
  mode: "list(debug|info)"
  text: str(1,3)
`
			issues := checkManifest([]byte(manifest))
			if len(issues) == 0 {
				t.Fatalf("option default mismatch %q was accepted", tc.options)
			}
			if !containsIssue(issues, tc.want) {
				t.Fatalf("expected issue mentioning %q, got:\n%s", tc.want, strings.Join(issues, "\n"))
			}
		})
	}
}

func TestUnknownOptionKey(t *testing.T) {
	manifest := `name: "App"
version: "1.0.0"
slug: app
description: "Test"
arch:
  - amd64
options:
  stray: 1
schema:
  count: int
`
	if issues := checkManifest([]byte(manifest)); len(issues) == 0 {
		t.Fatal("option key absent from schema should be rejected")
	}
}

func containsIssue(issues []string, substr string) bool {
	for _, issue := range issues {
		if strings.Contains(issue, substr) {
			return true
		}
	}
	return false
}
