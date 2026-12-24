package motherduck

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge"
	"github.com/pulumi/pulumi/pkg/v3/codegen/schema"
)

// docEdit replaces instructions in one upstream documentation page that are
// wrong or have no equivalent in Pulumi.
type docEdit struct {
	file string
	old  string
	new  string
}

// docEdits run on the upstream Markdown before examples are converted. Each one
// must match. Schema generation fails when an upstream release rewords the
// passage, so an outdated edit cannot go unnoticed.
var docEdits = []docEdit{
	{"access_token.md", "`create_before_destroy`", "the default create-before-delete order"},
	{"database.md", "Add `lifecycle { prevent_destroy = true }` for", "Set the `protect` resource option for"},
	{"database.md", "# lifecycle { prevent_destroy = true } to", "# the protect resource option to"},
	{"service_account.md", "# lifecycle { prevent_destroy = true } to", "# the protect resource option to"},
	{"service_account.md", "run `terraform state rm`", "run `pulumi state delete`"},
	{"service_account.md", "`terraform import` for", "`pulumi import` for"},
	{"service_account.md", "with `terraform state rm`", "with `pulumi state delete`"},
	{"role_grant.md", "`terraform state rm`", "`pulumi state delete`"},
	{"flight_run.md", "`terraform apply -refresh-only` and read `status` with `terraform state show`", "`pulumi refresh` and read the `status` output"},
	{"flight_run.md", "To prevent a dependent resource from changing until the run succeeds, add a\n`lifecycle` `precondition` to the dependent resource that checks the run's\n`status`. When the wait stops early, the precondition fails the dependent\nresource instead of applying it. Until the run succeeds, plans that include the\ndependent resource fail with the precondition error. Once the run succeeds, the\nnext apply refreshes `status` and applies the dependent resource.", "To prevent a dependent resource from changing until the run succeeds, check the\nrun's `status` in the program before creating the dependent resource."},
	{"flight_run.md", "# If the wait times out or is interrupted, the apply still succeeds. The\n# precondition keeps this view from being created until the run succeeds.\n", ""},
	{"dive.md", "fails but state records the written content, so the next apply retries only\nthe status and does not write the content again.", "fails. The next update writes the content and the status again."},
	{"agent_usage.md", "reports `run_finished_ts`. Provider versions earlier than 0.4.2 filter on\n`run_finished_ts`, so they fail to read this data source with a binder error.\nConfigurations that read this data source require provider version 0.4.2 or\nlater.", "reports `run_finished_ts`."},
	{"share_secure_view.md", "This resource requires provider v0.3.9 or later. A lock file that selects an\nearlier 0.3.x release reports an unsupported resource type, so run\n`terraform init -upgrade` after adding it.\n\n", ""},
	{"share_secure_view.md", "Add\n  `replace_triggered_by = [motherduck_share.<name>.created_ts]` so the same\n  apply recreates them, as in the example.", "Pass\n  the share's `created_ts` to the `replacement_trigger` resource option so the\n  same update recreates them."},
	{"dive_embed_session.md", "~> **Deprecated:** Use the [motherduck_dive_embed_session](../ephemeral-resources/dive_embed_session.md)\nephemeral resource instead. This data source stores the session credential in\nTerraform state.\n\n", ""},
	{"dive_embed_session.md", "# Deprecated. This data source stores the session credential in Terraform\n# state. Use the motherduck_dive_embed_session ephemeral resource instead.\n", ""},
	{"database.md", "`data.motherduck_database.warehouse.name`", "the `name` it returns"},
	{"secret.md", "`data.motherduck_secret.catalog.name`", "the `name` it returns"},
	{"flight_from_github.md", "Check them with a `postcondition` if a failed\n  sync must stop a run.", "Check them in the program if a failed\n  sync must stop a run."},
	{"flight_logs.md", "Set `filter` or `after_line_number`", "Set `filters` or `after_line_number`"},
}

// propertyEdit rewrites a description that comes from the upstream schema
// rather than from a documentation page. By then the bridge has expanded names
// into one variant per language, so the pattern has to allow for that markup.
type propertyEdit struct {
	token   string
	pattern *regexp.Regexp
	new     string
}

// githubLinkKeys matches the keys of the githubLink JSON object that are also
// property names elsewhere. The keys keep their spelling in every language.
var githubLinkKeys = regexp.MustCompile("<span [^>]*pulumi-lang-hcl=\"(`(?:path|include_config|include_schedule)`)\">[^<]*</span>")

// propertyEdits must all match, like docEdits.
var propertyEdits = []propertyEdit{
	{
		"motherduck:index/flightRun:FlightRun",
		regexp.MustCompile(`To gate them on success, add a .*? to each dependent resource that checks .*?\.(\s|$)`),
		"To gate them on success, check the run's status in the program before creating them.${1}",
	},
	{
		"motherduck:index/getDiveEmbedSession:getDiveEmbedSession",
		regexp.MustCompile(`The data source persists this sensitive value in Terraform state\.`),
		"Pulumi returns it as a plain value. Wrap it as a secret before exporting it or passing it to a resource.",
	},
	{"motherduck:index/getFlightRow:getFlightRow", githubLinkKeys, "${1}"},
	{"motherduck:index/getFlightsRow:getFlightsRow", githubLinkKeys, "${1}"},
	{
		// The bridge names the list input in the plural.
		"motherduck:index/getFlightLogs:getFlightLogs",
		regexp.MustCompile("<span [^>]*pulumi-lang-hcl=\"`filter`\">[^<]*</span>"),
		"`filters`",
	},
}

type docsEditor struct {
	applied map[int]bool
}

func newDocsEditor() *docsEditor {
	return &docsEditor{applied: map[int]bool{}}
}

// migrationSection matches the upstream advice to move from the Dive embed
// session data source to an ephemeral resource. Pulumi has no ephemeral
// resources, so the function is the supported way to create a session.
var migrationSection = regexp.MustCompile(`(?s)## Migrating to the ephemeral resource\n.*?(## Example Usage)`)

// writeOnlySection describes arguments that this package omits.
var writeOnlySection = regexp.MustCompile(`(?s)## Keep values out of state\n.*?\n(## )`)

func (d *docsEditor) editRules(defaults []tfbridge.DocsEdit) []tfbridge.DocsEdit {
	return append([]tfbridge.DocsEdit{{
		Path: "*",
		Edit: func(path string, content []byte) ([]byte, error) {
			// A resource and a data source can share a file name, so a miss
			// is only an error once every page was seen. See postProcess.
			for i, edit := range docEdits {
				if edit.file == filepath.Base(path) && bytes.Contains(content, []byte(edit.old)) {
					content = bytes.ReplaceAll(content, []byte(edit.old), []byte(edit.new))
					d.applied[i] = true
				}
			}
			content = writeOnlySection.ReplaceAll(content, []byte("$1"))
			return migrationSection.ReplaceAll(content, []byte("$1")), nil
		},
	}}, defaults...)
}

// postProcess finishes the generated schema: it verifies the edits above and
// rewrites the remaining prose for Pulumi.
func (d *docsEditor) postProcess(spec *schema.PackageSpec) {
	var stale []string
	for i, edit := range docEdits {
		if !d.applied[i] {
			stale = append(stale, fmt.Sprintf("%s: %q", edit.file, edit.old))
		}
	}
	for _, edit := range propertyEdits {
		if !edit.apply(spec) {
			stale = append(stale, fmt.Sprintf("%s: %q", edit.token, edit.pattern))
		}
	}
	if len(stale) > 0 {
		panic("documentation edits no longer match the upstream docs, update docEdits in provider/docs.go:\n  " +
			strings.Join(stale, "\n  "))
	}

	names := propertyNames(spec)
	forPulumi := func(text string) string { return forPulumi(keepLiterals(text, names)) }
	rewriteProperties := func(properties map[string]schema.PropertySpec) { rewriteProperties(properties, forPulumi) }
	rewriteObject := func(object *schema.ObjectTypeSpec) {
		object.Description = forPulumi(object.Description)
		rewriteProperties(object.Properties)
	}

	for token, resource := range spec.Resources {
		rewriteObject(&resource.ObjectTypeSpec)
		rewriteProperties(resource.InputProperties)
		if resource.StateInputs != nil {
			rewriteObject(resource.StateInputs)
		}
		resource.DeprecationMessage = forPulumi(resource.DeprecationMessage)
		spec.Resources[token] = resource
	}
	for token, function := range spec.Functions {
		if strings.HasPrefix(token, "pulumi:") {
			// Generated by the bridge. It describes Terraform itself.
			continue
		}
		function.Description = forPulumi(function.Description)
		function.DeprecationMessage = forPulumi(function.DeprecationMessage)
		if token == "motherduck:index/getDiveEmbedSession:getDiveEmbedSession" {
			function.DeprecationMessage = ""
		}
		if function.Inputs != nil {
			rewriteObject(function.Inputs)
		}
		if function.Outputs != nil {
			rewriteObject(function.Outputs)
		}
		if function.ReturnType != nil && function.ReturnType.ObjectTypeSpec != nil {
			rewriteObject(function.ReturnType.ObjectTypeSpec)
		}
		spec.Functions[token] = function
	}
	for token, typ := range spec.Types {
		rewriteObject(&typ.ObjectTypeSpec)
		spec.Types[token] = typ
	}
	rewriteObject(&spec.Provider.ObjectTypeSpec)
	rewriteProperties(spec.Provider.InputProperties)
	rewriteProperties(spec.Config.Variables)
}

func (e propertyEdit) apply(spec *schema.PackageSpec) bool {
	resource, function := spec.Resources[e.token], spec.Functions[e.token]
	groups := []map[string]schema.PropertySpec{
		resource.InputProperties, resource.Properties, spec.Types[e.token].Properties,
	}
	if resource.StateInputs != nil {
		groups = append(groups, resource.StateInputs.Properties)
	}
	if function.Inputs != nil {
		groups = append(groups, function.Inputs.Properties)
	}
	if function.Outputs != nil {
		groups = append(groups, function.Outputs.Properties)
	}
	if function.ReturnType != nil && function.ReturnType.ObjectTypeSpec != nil {
		groups = append(groups, function.ReturnType.ObjectTypeSpec.Properties)
	}
	matched := false
	for _, properties := range groups {
		for name, property := range properties {
			if e.pattern.MatchString(property.Description) {
				property.Description = e.pattern.ReplaceAllString(property.Description, e.new)
				properties[name] = property
				matched = true
			}
		}
	}
	return matched
}

func rewriteProperties(properties map[string]schema.PropertySpec, rewrite func(string) string) {
	for name, property := range properties {
		property.Description = rewrite(property.Description)
		property.DeprecationMessage = rewrite(property.DeprecationMessage)
		properties[name] = property
	}
}

// propertyNames returns the name of every property in the package.
func propertyNames(spec *schema.PackageSpec) map[string]bool {
	names := map[string]bool{}
	add := func(groups ...map[string]schema.PropertySpec) {
		for _, properties := range groups {
			for name := range properties {
				names[name] = true
			}
		}
	}
	add(spec.Provider.InputProperties, spec.Provider.Properties, spec.Config.Variables)
	for _, resource := range spec.Resources {
		add(resource.InputProperties, resource.Properties)
	}
	for _, function := range spec.Functions {
		if function.Inputs != nil {
			add(function.Inputs.Properties)
		}
		if function.Outputs != nil {
			add(function.Outputs.Properties)
		}
		if function.ReturnType != nil && function.ReturnType.ObjectTypeSpec != nil {
			add(function.ReturnType.ObjectTypeSpec.Properties)
		}
	}
	for _, typ := range spec.Types {
		add(typ.Properties)
	}
	return names
}

// languageSpan matches a name that the bridge spells once per language. The
// groups are the Node.js and the original spelling.
var languageSpan = regexp.MustCompile("<span pulumi-lang-nodejs=\"`([^`\"]*)`\"[^>]*pulumi-lang-hcl=\"(`[^`\"]*`)\">[^<]*</span>")

// resourceOptions are names that belong to Pulumi rather than to this package.
var resourceOptions = map[string]bool{"dependsOn": true, "protect": true, "replacementTrigger": true}

// keepLiterals restores values such as `read_scaling`. The bridge takes every
// word in backticks for a name and would document the value as `readScaling`,
// which MotherDuck rejects.
func keepLiterals(text string, names map[string]bool) string {
	return languageSpan.ReplaceAllStringFunc(text, func(span string) string {
		match := languageSpan.FindStringSubmatch(span)
		name := match[1]
		if names[name] || resourceOptions[name] || strings.Contains(name, ".") {
			return span
		}
		return match[2]
	})
}

var terraformWord = regexp.MustCompile(`\bTerraform\b`)

// forPulumi names Pulumi as the tool in prose. Fenced code is left alone.
func forPulumi(text string) string {
	parts := strings.Split(text, "```")
	for i := 0; i < len(parts); i += 2 {
		parts[i] = terraformWord.ReplaceAllString(parts[i], "Pulumi")
	}
	return strings.Join(parts, "```")
}
