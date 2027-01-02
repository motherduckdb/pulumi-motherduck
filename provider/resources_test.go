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
			if !attr.Sensitive() || slices.Contains(omitted[name], attribute) {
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
	forbidden := regexp.MustCompile(`\bTerraform\b|\bterraform (init|plan|apply|state|import)\b|prevent_destroy|precondition|\bmotherduck_[a-z]|\bdata\s+source\b|\b(the|next|first|at|on|until)\s+apply\b|\btaint|jsonencode|templatefile|\breplaceTriggeredBy\b`)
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
			if function.Inputs != nil {
				for name, property := range function.Inputs.Properties {
					check(token+"."+name, property.Description)
				}
			}
		}
	}
	for token, typ := range spec.Types {
		for name, property := range typ.Properties {
			check(token+"."+name, property.Description)
		}
	}
}

// TestPluralNamesAreDocumented finds properties that Pulumi names differently
// from Terraform. The prose has to use the name that a program can set.
func TestPluralNamesAreDocumented(t *testing.T) {
	renamed := map[string]bool{}
	for _, properties := range newMessages(Provider()).properties {
		for upstream, name := range properties {
			if name != tfbridge.TerraformToPulumiNameV2(upstream, nil, nil) {
				renamed[upstream] = true
			}
		}
	}
	delete(renamed, "filter") // see propertyEdits
	for _, name := range pluralNames {
		if !renamed[name] {
			t.Errorf("%s is in pluralNames but keeps its name", name)
		}
		delete(renamed, name)
	}
	for name := range renamed {
		t.Errorf("Pulumi renames %s, add it to pluralNames in docs.go", name)
	}
	_, spec := readSchema(t)
	description := spec.Resources["motherduck:index/table:Table"].Description
	if !strings.Contains(description, "`primaryKeys`") || strings.Contains(description, "`primary_key`") {
		t.Error("the Table description does not name the primaryKeys property")
	}
}

func TestNameTypes(t *testing.T) {
	upstream := newMessages(Provider())
	for in, want := range map[string]string{
		"Review them with motherduck_dive_grantees.":                                              "Review them with `getDiveGrantees`.",
		"For example `motherduck_share.url`.":                                                     "For example `share.url`.",
		"Use motherduck_flight.\n```hcl\nmotherduck_flight\n```\n":                                "Use `Flight`.\n```hcl\nmotherduck_flight\n```\n",
		"See <span pulumi-lang-hcl=\"`motherduck_share`\">`motherduck.Share`</span> data source.": "See `getShare` function.",
		"See <span pulumi-lang-hcl=\"`motherduck_share`\">`motherduck.Share`</span>.":             "See <span pulumi-lang-hcl=\"`motherduck_share`\">`motherduck.Share`</span>.",
	} {
		if got := nameTypes(in, upstream); got != want {
			t.Errorf("nameTypes(%q)\n got %q\nwant %q", in, got, want)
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

func TestDescriptionsKeepLiterals(t *testing.T) {
	span := func(name, original string) string {
		return fmt.Sprintf("<span pulumi-lang-nodejs=\"`%[1]s`\" pulumi-lang-python=\"`%[2]s`\" pulumi-lang-hcl=\"`%[2]s`\">`%[1]s`</span>", name, original)
	}
	names := map[string]bool{"tokenType": true}
	property, option := span("tokenType", "token_type"), span("dependsOn", "depends_on")
	got := keepLiterals(property+" is "+span("readScaling", "read_scaling")+", see "+option, names)
	if want := property + " is `read_scaling`, see " + option; got != want {
		t.Errorf("keepLiterals = %q, want %q", got, want)
	}

	// Values that programs compare or pass, in the generated schema.
	_, spec := readSchema(t)
	for _, check := range []struct{ text, value string }{
		{spec.Resources["motherduck:index/accessToken:AccessToken"].InputProperties["tokenType"].Description, "`read_scaling`"},
		{spec.Resources["motherduck:index/flightFromGithub:FlightFromGithub"].Properties["linkState"].Description, "`sync_failed`"},
		{spec.Types["motherduck:index/getFlightRow:getFlightRow"].Properties["githubLink"].Description, "`include_config`"},
		{spec.Resources["motherduck:index/trigger:Trigger"].InputProperties["level"].Description, "Defaults to `statement`"},
	} {
		if !strings.Contains(languageSpan.ReplaceAllString(check.text, ""), check.value) {
			t.Errorf("description does not contain the literal %s: %s", check.value, check.text)
		}
	}
}

func TestOmittedArgumentsStayOut(t *testing.T) {
	prov := Provider()
	data, spec := readSchema(t)
	for name, attributes := range omitted {
		res := prov.P.ResourcesMap().Get(name)
		generated := spec.Resources[string(prov.Resources[name].Tok)]
		for _, attribute := range attributes {
			if _, ok := res.Schema().GetOk(attribute); !ok {
				t.Errorf("%s.%s no longer exists upstream, remove it from omitted", name, attribute)
			}
			key := tfbridge.TerraformToPulumiNameV2(attribute, res.Schema(), nil)
			if _, ok := generated.InputProperties[key]; ok {
				t.Errorf("%s.%s must not be an input", name, key)
			}
		}
	}
	// A new write-only or timeouts argument upstream needs the same decision.
	if match := regexp.MustCompile(`"\w+Wo(Version)?"|"timeouts"|[Ww]rite-only (form|argument)`).Find(data); match != nil {
		t.Errorf("schema.json contains %s, add the argument to omitted", match)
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

// A YAML block has no escapes, so a backslash before a quote would reach the
// Python code of a Flight or the SQL of a trigger.
func TestYAMLExamplesHaveNoEscapedQuotes(t *testing.T) {
	_, spec := readSchema(t)
	descriptions := map[string]string{}
	for token, resource := range spec.Resources {
		descriptions[token] = resource.Description
	}
	for token, function := range spec.Functions {
		descriptions[token] = function.Description
	}
	for token, description := range descriptions {
		if unescapeYAML(description) != description {
			t.Errorf("%s has a YAML example with escaped quotes. Run make generate.", token)
		}
	}

	example := "```yaml\nname: \"a \\\"b\\\"\"\ncode: |\n  print(\\\"x\\\")\n\n  y = \\\"z\\\"\nlast: \"\\\"\"\n```\nprose \\\"q\\\""
	want := "```yaml\nname: \"a \\\"b\\\"\"\ncode: |\n  print(\"x\")\n\n  y = \"z\"\nlast: \"\\\"\"\n```\nprose \\\"q\\\""
	if got := unescapeYAML(example); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}
