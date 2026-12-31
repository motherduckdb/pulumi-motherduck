package motherduck

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge"
	shimapi "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfshim"
)

// messageEdits turn Terraform instructions into the Pulumi ones, in order.
// TestMessagesNamePulumi runs them on every message of the upstream provider
// and fails when an upgrade brings wording that they do not cover.
var messageEdits = []struct{ old, new string }{
	{"(in an `import` block or with `terraform import`)", "with `pulumi import`"},
	{"for example `terraform apply -refresh-only` followed by `terraform state show` on this resource", "for example `pulumi refresh`"},
	{"add a lifecycle precondition on them that checks", "check in the program that"},
	{"Run `terraform plan` again", "Run `pulumi refresh`, then `pulumi up`"},
	{"so that the plan replaces", "so that it replaces"},
	{"require admin_token or", "require adminToken or"},
	{"so terraform apply will fail", "so `pulumi up` will fail"},
	{"with terraform apply -replace", "with `pulumi up --target-replace`"},
	{"`terraform apply -refresh-only`", "`pulumi refresh`"},
	{"`terraform state rm`", "`pulumi state delete`"},
	{"`terraform state show`", "`pulumi stack --show-ids`"},
	{"`terraform destroy -target`", "`pulumi destroy --target`"},
	{"`terraform import`", "`pulumi import`"},
	{"Start a new Terraform process", "Run Pulumi again"},
	{"Review a new plan before applying.", "Review `pulumi preview` before updating."},
	{"instead of failing the apply, so the next apply does", "instead of failing the update, so the next update does"},
	{"in this apply", "in this update"},
	{"The next apply", "The next update"},
	{"the next apply", "the next update"},
	{"the next plan", "the next update"},
	{"The next plan can show an update", "The next preview can show an update"},
	{"This plan changes", "This update changes"},
	{"differs from the plan", "differs from the program"},
	{"In the same configuration", "In the same program"},
	{"in the same configuration", "in the same program"},
	{"Restore the previous description in the configuration", "Restore the previous description in the program"},
	{"jsonencode({ region = \"emea\" })", "`{\"region\": \"emea\"}`"},
	// Property names outside backticks. The code span rule translates them.
	{"do not support cooldown_seconds", "do not support a cooldown"},
	{"Remove read_write_cooldown_seconds or choose a non-Pulse read_write_instance_size", "Remove `read_write_cooldown_seconds` or choose a non-Pulse `read_write_instance_size`"},
	{"Remove read_scaling_cooldown_seconds or choose a non-Pulse read_scaling_instance_size", "Remove `read_scaling_cooldown_seconds` or choose a non-Pulse `read_scaling_instance_size`"},
	{"Unable to parse MotherDuck include_pattern", "Unable to parse MotherDuck `include_pattern`"},
	{"quoting in secret_sql.", "quoting in `secret_sql`."},
	{"Check link_state and", "Check `link_state` and"},
	{"clear operation for access_token_name.", "clear operation for `access_token_name`."},
	{"Flight instance_type ", "Flight `instance_type` "},
	{"does not accept role_names in this session. Omit role_names and", "does not accept `role_names` in this session. Omit `role_names` and"},
	{"with grantee_type = \"role\" per role. Set access = \"user\" to", "with `grantee_type = \"role\"` per role. Set `access = \"user\"` to"},
	{"filter and after_line_number cannot be combined with offset. Use after_line_number to", "`filter` and `after_line_number` cannot be combined with `offset`. Use `after_line_number` to"},
	{"filter and after_line_number read forward, so they cannot be combined with order = \"desc\"", "`filter` and `after_line_number` read forward, so they cannot be combined with `order = \"desc\"`"},
	{"flight_id and run_number are required", "`flight_id` and `run_number` are required"},
	{"end_time %s must be later than start_time %s", "`end_time` %s must be later than `start_time` %s"},
	{"ignores session_name and session_hint when", "ignores `session_name` and `session_hint` when"},
	{"set session_name or session_hint, not both", "set `session_name` or `session_hint`, not both"},
	{"conflicts with session_name and session_hint", "conflicts with `session_name` and `session_hint`"},
	{"Use session_name instead. MotherDuck treats session_hint as a deprecated alias for session_name.", "Use `session_name` instead. MotherDuck treats `session_hint` as a deprecated alias for `session_name`."},
	{"initial_state could", "`initial_state` could"},
	{"initial_state encodes", "`initial_state` encodes"},
	{"initial_state must", "`initial_state` must"},
	{"required_resources encodes", "`required_resources` encodes"},
	{"unable to read required_resources", "unable to read `required_resources`"},
	{" data source", " function"},
}

var (
	requiredName  = regexp.MustCompile(`^([a-z]+(?:_[a-z]+)+) is required$`)
	codeSpan      = regexp.MustCompile("`[^`\n]+`")
	snakeCase     = regexp.MustCompile(`\b[a-z][a-z0-9]*(?:_[a-z0-9]+)+\b`)
	terraformType = regexp.MustCompile(`(^|[^"\w])(motherduck_[a-z0-9_]+)(\.<name>)?( data source)?`)
)

// messages rewrites the diagnostics of the Terraform provider for Pulumi.
type messages struct {
	resources  map[string]string            // motherduck_role_grant to RoleGrant
	functions  map[string]string            // motherduck_database to getDatabase
	properties map[string]map[string]string // names per Terraform type, "" for the provider, nested ones included
}

func newMessages(info tfbridge.ProviderInfo) *messages {
	m := &messages{resources: map[string]string{}, functions: map[string]string{}, properties: map[string]map[string]string{}}
	add := func(typ string, schema shimapi.SchemaMap, fields map[string]*tfbridge.SchemaInfo) {
		if m.properties[typ] == nil {
			m.properties[typ] = map[string]string{}
		}
		schema.Range(func(name string, _ shimapi.Schema) bool {
			m.properties[typ][name] = tfbridge.TerraformToPulumiNameV2(name, schema, fields)
			return true
		})
		// A nested property can share its name with one of the resource, such as
		// the name of a table column. The resource's own spelling wins.
		schema.Range(func(_ string, property shimapi.Schema) bool {
			if nested := nestedSchema(property); nested != nil {
				nested.Range(func(name string, _ shimapi.Schema) bool {
					if m.properties[typ][name] == "" {
						m.properties[typ][name] = tfbridge.TerraformToPulumiNameV2(name, nested, nil)
					}
					return true
				})
			}
			return true
		})
	}
	info.P.DataSourcesMap().Range(func(name string, source shimapi.Resource) bool {
		m.functions[name] = info.DataSources[name].Tok.Name().String()
		add(name, source.Schema(), info.DataSources[name].Fields)
		return true
	})
	info.P.ResourcesMap().Range(func(name string, resource shimapi.Resource) bool {
		m.resources[name] = info.Resources[name].Tok.Name().String()
		add(name, resource.Schema(), info.Resources[name].Fields)
		return true
	})
	add("", info.P.Schema(), info.Config)
	return m
}

// nestedSchema returns the schema of the objects in a property, or nil when
// the property holds plain values.
func nestedSchema(property shimapi.Schema) shimapi.SchemaMap {
	switch elem := property.Elem().(type) {
	case shimapi.Resource:
		return elem.Schema()
	case shimapi.Schema:
		return nestedSchema(elem)
	}
	return nil
}

// rewrite translates the text and moves the attribute into it. The bridge
// prints attributes of these calls in Terraform syntax.
func (m *messages) rewrite(typ string, diagnostics []*tfprotov6.Diagnostic) {
	m.rewriteText(typ, diagnostics)
	for _, d := range diagnostics {
		if d.Attribute == nil {
			continue
		}
		if path := m.path(typ, d.Attribute); path != "" {
			d.Detail = "Property `" + path + "`: " + d.Detail
		}
		d.Attribute = nil
	}
}

// rewriteText leaves the attribute alone. The bridge translates it itself
// when it validates inputs.
func (m *messages) rewriteText(typ string, diagnostics []*tfprotov6.Diagnostic) {
	for _, d := range diagnostics {
		d.Summary, d.Detail = m.translate(typ, d.Summary), m.translate(typ, d.Detail)
	}
}

func (m *messages) translate(typ, text string) string {
	text = terraformType.ReplaceAllStringFunc(text, func(match string) string {
		groups := terraformType.FindStringSubmatch(match)
		resource, isResource := m.resources[groups[2]]
		function, isFunction := m.functions[groups[2]]
		switch {
		case isFunction && (groups[4] != "" || !isResource):
			if groups[4] != "" {
				function += " function"
			}
			return groups[1] + function
		case isResource && groups[3] != "":
			// `motherduck_database.<name>.name` is the name output.
			return groups[1] + strings.ToLower(resource[:1]) + resource[1:] + groups[4]
		case isResource:
			return groups[1] + resource + groups[4]
		}
		return match
	})
	for _, edit := range messageEdits {
		text = strings.ReplaceAll(text, edit.old, edit.new)
	}
	text = requiredName.ReplaceAllString(text, "`$1` is required")
	text = codeSpan.ReplaceAllStringFunc(text, func(span string) string {
		return snakeCase.ReplaceAllStringFunc(span, func(name string) string { return m.property(typ, name) })
	})
	return terraformWord.ReplaceAllString(text, "Pulumi")
}

// property returns the Pulumi name of an attribute. It prefers the resource
// that reports the message, and leaves names alone that no resource has.
func (m *messages) property(typ, name string) string {
	if pulumi, ok := m.properties[typ][name]; ok {
		return pulumi
	}
	found := ""
	for _, names := range m.properties {
		if pulumi, ok := names[name]; ok && (found == "" || pulumi < found) {
			found = pulumi
		}
	}
	if found == "" {
		return name
	}
	return found
}

func (m *messages) path(typ string, attribute *tftypes.AttributePath) string {
	var path strings.Builder
	for i, step := range attribute.Steps() {
		switch step := step.(type) {
		case tftypes.AttributeName:
			if i > 0 {
				path.WriteString(".")
			}
			path.WriteString(m.property(typ, string(step)))
		case tftypes.ElementKeyString:
			path.WriteString(`["` + string(step) + `"]`)
		case tftypes.ElementKeyInt:
			fmt.Fprintf(&path, "[%d]", int64(step))
		}
	}
	return path.String()
}
