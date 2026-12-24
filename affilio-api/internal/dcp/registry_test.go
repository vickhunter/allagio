package dcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestServerJSONMatchesRegistry(t *testing.T) {
	raw := readRepoFile(t, "server.json")
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["packages"]; ok {
		t.Fatal("server.json must not declare packages until the npm package is published")
	}
	var got ServerDocument
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := RegistryServer()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("server.json drifted from RegistryServer:\n got %#v\nwant %#v", got, want)
	}
	if len(got.Description) == 0 || len(got.Description) > 100 {
		t.Fatalf("description length %d, want 1..100", len(got.Description))
	}
	if strings.Contains(strings.ToLower(got.Description), "test mode") {
		t.Error("registry description still mentions test mode")
	}
	if regexp.MustCompile(`(?i)\bads\b|fully\s+automatic`).Match(raw) {
		t.Error("server.json contains forbidden public copy")
	}
	validateJSON(t, "mcp-server.schema.json", raw)

	tooLong := got
	tooLong.Description = strings.Repeat("a", 101)
	encoded, err := json.Marshal(tooLong)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateJSONErr("mcp-server.schema.json", encoded); err == nil {
		t.Fatal("schema accepted a description longer than 100 characters")
	}
}

func TestGlamaJSON(t *testing.T) {
	raw := readRepoFile(t, "glama.json")
	var doc struct {
		Schema      string   `json:"$schema"`
		Maintainers []string `json:"maintainers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Schema != "https://glama.ai/mcp/schemas/server.json" {
		t.Fatalf("schema %q", doc.Schema)
	}
	if len(doc.Maintainers) != 1 || doc.Maintainers[0] != "vickhunter" {
		t.Fatalf("maintainers %#v", doc.Maintainers)
	}
	validateJSON(t, "glama-server.schema.json", raw)
}

func TestCatalogToolNames(t *testing.T) {
	names := CatalogToolNames()
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			t.Fatalf("duplicate tool %s", name)
		}
		seen[name] = true
	}
	for _, tool := range AllTools() {
		if !seen[tool.Name] {
			t.Fatalf("catalog missing %s", tool.Name)
		}
	}
	if !seen[HostedSearchTool] || !seen[HostedFetchTool] {
		t.Fatalf("catalog %v", names)
	}
}

func readRepoFile(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func validateJSON(t *testing.T, schemaName string, doc []byte) {
	t.Helper()
	if err := validateJSONErr(schemaName, doc); err != nil {
		t.Fatal(err)
	}
}

func validateJSONErr(schemaName string, doc []byte) error {
	schemaPath, err := filepath.Abs(filepath.Join("testdata", schemaName))
	if err != nil {
		return err
	}
	schemaFile, err := os.Open(schemaPath)
	if err != nil {
		return err
	}
	defer schemaFile.Close()
	var schemaDoc any
	if err := json.NewDecoder(schemaFile).Decode(&schemaDoc); err != nil {
		return err
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(schemaPath, schemaDoc); err != nil {
		return err
	}
	schema, err := compiler.Compile(schemaPath)
	if err != nil {
		return err
	}
	var value any
	if err := json.Unmarshal(doc, &value); err != nil {
		return err
	}
	return schema.Validate(value)
}
