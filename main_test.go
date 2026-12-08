package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runOK(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %s", code, stderr.String())
	}
	return strings.TrimSpace(stdout.String())
}

func TestJSONNestedKey(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.json",
		`{"server": {"port": 8080, "name": "app"}, "debug": true}`)

	if got := runOK(t, path, "server.port"); got != "8080" {
		t.Errorf("got %q, want 8080", got)
	}
	if got := runOK(t, path, "debug"); got != "true" {
		t.Errorf("got %q, want true", got)
	}
}

func TestMissingFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{filepath.Join(t.TempDir(), "nope.yaml"), "key"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "cfgrdr:") {
		t.Errorf("stderr = %q, want cfgrdr error", stderr.String())
	}
}

func TestMissingKey(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "server:\n  port: 8080\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{path, "server.missing"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), `no value for key "server.missing"`) {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestYAML(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", `
database:
  host: db.internal
  port: 5432
`)
	if got := runOK(t, path, "database.host"); got != "db.internal" {
		t.Errorf("got %q, want db.internal", got)
	}
	if got := runOK(t, path, "database.port"); got != "5432" {
		t.Errorf("got %q, want 5432", got)
	}
}

func TestTOML(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.toml", `
[server]
port = 9090
title = "cfgrdr"
`)
	if got := runOK(t, path, "server.port"); got != "9090" {
		t.Errorf("got %q, want 9090", got)
	}
	if got := runOK(t, path, "server.title"); got != "cfgrdr" {
		t.Errorf("got %q, want cfgrdr", got)
	}
}

func TestINI(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.ini", `
[service]
host = localhost
`)
	if got := runOK(t, path, "service.host"); got != "localhost" {
		t.Errorf("got %q, want localhost", got)
	}
}

func TestEnvFile(t *testing.T) {
	path := writeFile(t, t.TempDir(), ".env", "APP_HOST=localhost\nAPP_PORT=3000\n")
	if got := runOK(t, path, "APP_HOST"); got != "localhost" {
		t.Errorf("got %q, want localhost", got)
	}
}

func TestHCL(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.hcl", `
host = "localhost"

service {
  port = 8080
}
`)
	if got := runOK(t, path, "host"); got != "localhost" {
		t.Errorf("got %q, want localhost", got)
	}
	// HCL v1 decodes blocks into lists of maps (a viper/HCL quirk), so
	// blocks are fetched whole rather than traversed.
	got := runOK(t, path, "service")
	var blocks []map[string]any
	if err := json.Unmarshal([]byte(got), &blocks); err != nil {
		t.Fatalf("output is not valid JSON: %v (%q)", err, got)
	}
	if len(blocks) != 1 || blocks[0]["port"] != float64(8080) {
		t.Errorf("got %v, want one block with port 8080", blocks)
	}
}

func TestJavaProperties(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.properties", `
app.name = cfgrdr
app.port = 3000
`)
	if got := runOK(t, path, "app.name"); got != "cfgrdr" {
		t.Errorf("got %q, want cfgrdr", got)
	}
}

func TestTypeOverride(t *testing.T) {
	// YAML content in a file whose extension gives no hint.
	path := writeFile(t, t.TempDir(), "config.conf", "greeting: hello\n")
	if got := runOK(t, "-t", "yaml", path, "greeting"); got != "hello" {
		t.Errorf("got %q, want hello", got)
	}
	// Shorthand flag.
	if got := runOK(t, "-t=yaml", path, "greeting"); got != "hello" {
		t.Errorf("got %q, want hello", got)
	}
}

func TestComplexValuePrintsJSON(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", `
ports:
  - 80
  - 443
server:
  name: app
  replicas: 3
`)
	got := runOK(t, path, "ports")
	var decoded []int
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v (%q)", err, got)
	}
	if len(decoded) != 2 || decoded[0] != 80 || decoded[1] != 443 {
		t.Errorf("got %v, want [80 443]", decoded)
	}

	got = runOK(t, path, "server")
	var m map[string]any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("output is not valid JSON: %v (%q)", err, got)
	}
	if m["name"] != "app" {
		t.Errorf("got %v, want name=app", m)
	}
}

func TestListKeys(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", `
server:
  host: db.internal
  port: 5432
debug: true
`)
	got := runOK(t, "-list", path)
	want := "debug\nserver.host\nserver.port"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestListKeysJSON(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.json", `{"app": {"name": "cfgrdr"}, "debug": false}`)
	got := runOK(t, "-list", path)
	want := "app.name\ndebug"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestListMutuallyExclusiveWithKey(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "server:\n  port: 80\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-list", path, "server.port"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "mutually exclusive") {
		t.Errorf("stderr = %q, want mutually-exclusive error", stderr.String())
	}
}

func TestListRequiresConfigFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-list"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
}

func TestOutputJSONCompact(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", `
server:
  host: db.internal
  port: 5432
`)
	got := runOK(t, "-o", "json", path, "server")
	want := `{"host":"db.internal","port":5432}`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOutputJSONPretty(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", `
server:
  host: db.internal
  port: 5432
`)
	got := runOK(t, "-o", "json", "-pretty", path, "server")
	want := "{\n  \"host\": \"db.internal\",\n  \"port\": 5432\n}"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOutputJSONScalars(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "name: cfgrdr\nport: 8080\ndebug: true\n")
	if got := runOK(t, "--output=json", path, "name"); got != `"cfgrdr"` {
		t.Errorf("string: got %q, want %q", got, `"cfgrdr"`)
	}
	if got := runOK(t, "-o", "json", path, "port"); got != "8080" {
		t.Errorf("number: got %q, want 8080", got)
	}
	if got := runOK(t, "-o", "json", path, "debug"); got != "true" {
		t.Errorf("bool: got %q, want true", got)
	}
}

func TestOutputJSONListEmitsWholeConfig(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "debug: true\nserver:\n  port: 5432\n")
	got := runOK(t, "-list", "-o", "json", path)
	want := `{"debug":true,"server":{"port":5432}}`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOutputJSONListPretty(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "debug: true\nserver:\n  port: 5432\n")
	got := runOK(t, "-list", "-o", "json", "-pretty", path)
	want := "{\n  \"debug\": true,\n  \"server\": {\n    \"port\": 5432\n  }\n}"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestListJSONConvertsFormat(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.toml", "[database]\nhost = \"db.internal\"\nport = 5432\n")
	got := runOK(t, "-list", "-o", "json", path)
	want := `{"database":{"host":"db.internal","port":5432}}`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestListOutputYAML(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.toml", "[database]\nhost = \"db.internal\"\nport = 5432\n")
	got := runOK(t, "-list", "-o", "yaml", path)
	want := "database:\n    host: db.internal\n    port: 5432"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestListOutputTOML(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "debug: true\nserver:\n  host: db.internal\n  port: 5432\n")
	got := runOK(t, "-list", "-o", "toml", path)
	want := "debug = true\n\n[server]\nhost = 'db.internal'\nport = 5432"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOutputYAMLValue(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.json", `{"server": {"host": "db.internal", "port": 5432}}`)
	got := runOK(t, "-o", "yaml", path, "server")
	want := "host: db.internal\nport: 5432"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOutputTOMLValue(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "database:\n  host: db.internal\n  port: 5432\n")
	got := runOK(t, "-o", "toml", path, "database")
	want := "host = 'db.internal'\nport = 5432"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOutputTOMLScalarFails(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "port: 5432\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-o", "toml", path, "port"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "requires a table") {
		t.Errorf("stderr = %q, want table-required error", stderr.String())
	}
}

func TestOutputTextExplicit(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "name: cfgrdr\n")
	if got := runOK(t, "-o", "text", path, "name"); got != "cfgrdr" {
		t.Errorf("got %q, want cfgrdr", got)
	}
}

func TestOutputInvalidFormat(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "a: 1\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-o", "xml", path, "a"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "invalid -output") {
		t.Errorf("stderr = %q, want invalid-format error", stderr.String())
	}
}

func TestPrettyRequiresJSONOutput(t *testing.T) {
	path := writeFile(t, t.TempDir(), "config.yaml", "a: 1\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-pretty", path, "a"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "-output json") {
		t.Errorf("stderr = %q, want -output json requirement error", stderr.String())
	}
}

func TestWrongArgCount(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"only-one-arg"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
}

