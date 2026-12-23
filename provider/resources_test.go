package motherduck

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	pfbridge "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge"
	shimapi "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfshim"
	"github.com/pulumi/pulumi/pkg/v3/codegen/schema"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource/plugin"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"

	"github.com/motherduckdb/terraform-provider-motherduck/shim"
)

type (
	tfResource = shimapi.Resource
	tfSchema   = shimapi.Schema
)

const schemaFile = "cmd/pulumi-resource-motherduck/schema.json"

// createBeforeDelete lists the resources that keep the Pulumi default order.
// A new upstream resource has to be added here or to deleteBeforeReplace.
var createBeforeDelete = []string{
	"motherduck_access_token",       // rotation issues the new token first
	"motherduck_dive",               // identified by a generated ID
	"motherduck_flight",             // identified by a generated ID
	"motherduck_flight_from_github", // identified by a generated ID
	"motherduck_flight_run",         // every run is a new object
	"motherduck_guide",              // identified by a generated ID
}

func readSchema(t *testing.T) ([]byte, schema.PackageSpec) {
	t.Helper()
	data, err := os.ReadFile(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	var spec schema.PackageSpec
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	return data, spec
}

func TestSchemaCoversUpstream(t *testing.T) {
	prov := Provider()
	_, spec := readSchema(t)

	prov.P.ResourcesMap().Range(func(name string, _ tfResource) bool {
		if _, ok := spec.Resources[string(prov.Resources[name].Tok)]; !ok {
			t.Errorf("%s is missing from %s, run make generate", name, schemaFile)
		}
		return true
	})
	prov.P.DataSourcesMap().Range(func(name string, _ tfResource) bool {
		if _, ok := spec.Functions[string(prov.DataSources[name].Tok)]; !ok {
			t.Errorf("%s is missing from %s, run make generate", name, schemaFile)
		}
		return true
	})
	if got, want := len(spec.Resources), prov.P.ResourcesMap().Len(); got != want {
		t.Errorf("schema has %d resources, upstream has %d", got, want)
	}
}

func TestEveryResourceHasAReplacementOrder(t *testing.T) {
	prov := Provider()
	prov.P.ResourcesMap().Range(func(name string, _ tfResource) bool {
		first, second := slices.Contains(deleteBeforeReplace, name), slices.Contains(createBeforeDelete, name)
		if first == second {
			t.Errorf("%s must be in exactly one of deleteBeforeReplace and createBeforeDelete", name)
		}
		if prov.Resources[name].DeleteBeforeReplace != first {
			t.Errorf("%s: DeleteBeforeReplace = %t, want %t", name, !first, first)
		}
		return true
	})
}

func TestSensitivePropertiesAreSecret(t *testing.T) {
	prov := Provider()
	_, spec := readSchema(t)

	for _, name := range []string{"token", "adminToken"} {
		if !spec.Config.Variables[name].Secret {
			t.Errorf("config %s must be secret", name)
		}
		if !spec.Provider.InputProperties[name].Secret {
			t.Errorf("provider input %s must be secret", name)
		}
	}
	prov.P.ResourcesMap().Range(func(name string, res tfResource) bool {
		info := prov.Resources[name]
		res.Schema().Range(func(attribute string, attr tfSchema) bool {
			if !attr.Sensitive() {
				return true
			}
			key := tfbridge.TerraformToPulumiNameV2(attribute, res.Schema(), info.Fields)
			generated := spec.Resources[string(info.Tok)]
			if !generated.Properties[key].Secret {
				t.Errorf("%s.%s is sensitive upstream but the output is not a Pulumi secret", name, key)
			}
			if (attr.Required() || attr.Optional()) && !generated.InputProperties[key].Secret {
				t.Errorf("%s.%s is sensitive upstream but the input is not a Pulumi secret", name, key)
			}
			return true
		})
		return true
	})
}

func TestNamesStayRequired(t *testing.T) {
	prov := Provider()
	_, spec := readSchema(t)
	prov.P.ResourcesMap().Range(func(name string, res tfResource) bool {
		attr, ok := res.Schema().GetOk("name")
		if ok && attr.Required() && !slices.Contains(spec.Resources[string(prov.Resources[name].Tok)].RequiredInputs, "name") {
			t.Errorf("%s: name must stay a required input", name)
		}
		return true
	})
}

func TestCredentialsHaveNoDefault(t *testing.T) {
	_, spec := readSchema(t)
	for name, property := range spec.Provider.InputProperties {
		if property.Default != nil || property.DefaultInfo != nil {
			t.Errorf("provider input %s has a default, which copies environment values into the state", name)
		}
	}
}

func TestDescriptionsNamePulumi(t *testing.T) {
	_, spec := readSchema(t)
	span := regexp.MustCompile(`(?s)<span[^>]*>(.*?)</span>`)
	forbidden := regexp.MustCompile(`\bTerraform\b|\bterraform (init|plan|apply|state|import)\b|prevent_destroy|precondition`)
	check := func(token, text string) {
		for i, part := range strings.Split(span.ReplaceAllString(text, "$1"), "```") {
			if match := forbidden.FindString(part); i%2 == 0 && match != "" {
				t.Errorf("%s: description still says %q", token, match)
			}
		}
	}
	for token, res := range spec.Resources {
		check(token, res.Description)
		for name, property := range res.InputProperties {
			check(token+"."+name, property.Description)
		}
		for name, property := range res.Properties {
			check(token+"."+name, property.Description)
		}
	}
	for token, function := range spec.Functions {
		if !strings.HasPrefix(token, "pulumi:") {
			check(token, function.Description)
		}
	}
}

func TestForPulumiKeepsCode(t *testing.T) {
	got := forPulumi("Terraform owns it.\n```hcl\n# Terraform\n```\nTerraform state")
	want := "Pulumi owns it.\n```hcl\n# Terraform\n```\nPulumi state"
	if got != want {
		t.Errorf("forPulumi = %q, want %q", got, want)
	}
}

// A changed write-only value is invisible to the diff. The documentation tells
// users to change the version, so this has to keep working.
func TestWriteOnlyChangeNeedsVersion(t *testing.T) {
	ctx := context.Background()
	packageSchema, _ := readSchema(t)
	prov := Provider()
	server, err := pfbridge.NewProvider(ctx, prov, pfbridge.ProviderMetadata{PackageSchema: packageSchema})
	if err != nil {
		t.Fatal(err)
	}
	config := resource.PropertyMap{"token": resource.NewStringProperty("not-a-token")}
	if _, err := server.Configure(ctx, plugin.ConfigureRequest{Inputs: config}); err != nil {
		t.Fatal(err)
	}
	inputs := func(value string, version float64) resource.PropertyMap {
		return resource.NewPropertyMapFromMap(map[string]any{
			"name": "s", "type": "s3", "paramsWoVersion": version,
			"paramsWo": map[string]any{"key_id": "k", "secret": value},
		})
	}
	state := inputs("old", 1)
	delete(state, "paramsWo")
	state["id"] = resource.NewStringProperty("s")
	state["__meta"] = resource.NewStringProperty(fmt.Sprintf(`{"schema_version":"%d"}`,
		prov.P.ResourcesMap().Get("motherduck_secret").SchemaVersion()))
	for _, tt := range []struct {
		name    string
		version float64
		want    plugin.DiffChanges
	}{{"value only", 1, plugin.DiffNone}, {"value and version", 2, plugin.DiffSome}} {
		diff, err := server.Diff(ctx, plugin.DiffRequest{
			URN: resource.NewURN("test", "test", "", "motherduck:index/secret:Secret", "s"), Name: "s",
			Type: "motherduck:index/secret:Secret", ID: "s",
			OldInputs: inputs("old", 1), OldOutputs: state, NewInputs: inputs("new", tt.version),
		})
		if err != nil {
			t.Fatal(err)
		}
		if diff.Changes != tt.want {
			t.Errorf("%s: changes = %v, want %v", tt.name, diff.Changes, tt.want)
		}
	}
}

func TestUpstreamVersionIsKnown(t *testing.T) {
	if got := shim.UpstreamVersion(); !regexp.MustCompile(`^\d+\.\d+\.\d+`).MatchString(got) {
		t.Errorf("UpstreamVersion = %q, want a semantic version", got)
	}
}

// TestReplacementOrder asks the provider server for a diff, the same call the
// Pulumi engine makes. Planning these changes needs no MotherDuck connection.
// Column type changes do, so scripts/test-live.sh covers those.
func TestReplacementOrder(t *testing.T) {
	ctx := context.Background()
	packageSchema, _ := readSchema(t)
	prov := Provider()
	server, err := pfbridge.NewProvider(ctx, prov, pfbridge.ProviderMetadata{PackageSchema: packageSchema})
	if err != nil {
		t.Fatal(err)
	}
	config := resource.PropertyMap{"token": resource.NewStringProperty("not-a-token")}
	if _, err := server.Configure(ctx, plugin.ConfigureRequest{Inputs: config}); err != nil {
		t.Fatal(err)
	}

	table := func(name string) map[string]any {
		return map[string]any{
			"database": "analytics", "schema": "app", "name": name,
			"columns": map[string]any{"id": "INTEGER"},
		}
	}
	// The bridge records the upstream schema version in the state.
	schemaVersion := map[tokens.Type]int{}
	prov.P.ResourcesMap().Range(func(name string, res tfResource) bool {
		schemaVersion[prov.Resources[name].Tok] = res.SchemaVersion()
		return true
	})
	tests := []struct {
		name, token, id string
		old, new        map[string]any
		replace, first  bool
	}{
		{"schema rename", "schema:Schema", "analytics.app",
			map[string]any{"database": "analytics", "name": "app"},
			map[string]any{"database": "analytics", "name": "serving"}, true, true},
		{"view query", "view:View", "analytics.app.v",
			map[string]any{"database": "analytics", "schema": "app", "name": "v", "query": "SELECT 1"},
			map[string]any{"database": "analytics", "schema": "app", "name": "v", "query": "SELECT 2"}, false, false},
		{"table rename", "table:Table", "analytics.app.facts", table("facts"), table("events"), true, true},
		{"table unchanged", "table:Table", "analytics.app.facts", table("facts"), table("facts"), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ := tokens.Type("motherduck:index/" + tt.token)
			urn := resource.NewURN("test", "test", "", typ, "r")
			old := resource.NewPropertyMapFromMap(tt.old)
			state := old.Copy()
			state["id"] = resource.NewStringProperty(tt.id)
			state["__meta"] = resource.NewStringProperty(fmt.Sprintf(`{"schema_version":"%d"}`, schemaVersion[typ]))
			diff, err := server.Diff(ctx, plugin.DiffRequest{
				URN: urn, Name: "r", Type: typ, ID: resource.ID(tt.id),
				OldInputs: old, OldOutputs: state, NewInputs: resource.NewPropertyMapFromMap(tt.new),
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := len(diff.ReplaceKeys) > 0; got != tt.replace {
				t.Errorf("replace = %t (%v), want %t", got, diff.ReplaceKeys, tt.replace)
			}
			if diff.DeleteBeforeReplace != tt.first {
				t.Errorf("DeleteBeforeReplace = %t, want %t", diff.DeleteBeforeReplace, tt.first)
			}
		})
	}
}
