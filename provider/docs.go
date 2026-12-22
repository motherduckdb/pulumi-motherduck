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
	{"secret.md", "## Keep values out of state\n\nWith Terraform 1.11 or later, set the values in `params_wo` or\n`flight_params_wo` instead. Terraform sends these write-only arguments to\nMotherDuck and stores them in neither the plan nor the state.", "## Write-only arguments\n\n`params_wo` and `flight_params_wo` are the write-only forms of `params` and\n`flight_params`. " + writeOnlyNote},
	{"secret.md", "Terraform cannot detect a change in a value it does not store. Set", "A change in a write-only value alone does not update the secret. Set"},
	{"secret.md", "The update rewrites the secret and removes the values from state.\nEarlier state versions kept by the backend still contain them.", "The update rewrites the secret."},
	{"secret.md", "  # Not stored in the plan or the state. Requires Terraform 1.11 or later.\n", ""},
}

// writeOnlyNote corrects the upstream claim that write-only values stay out of
// the state. The Pulumi engine records every input, encrypted when secret.
const writeOnlyNote = "Pulumi records resource inputs, so the values are still stored in the Pulumi state, encrypted as secrets."

// propertyEdit rewrites a description that comes from the upstream schema
// rather than from a documentation page. By then the bridge has expanded names
// into one variant per language, so the pattern has to allow for that markup.
type propertyEdit struct {
	token   string
	pattern *regexp.Regexp
	new     string
}

// propertyEdits must all match, like docEdits.
var propertyEdits = []propertyEdit{
	{
		"motherduck:index/secret:Secret",
		regexp.MustCompile(`Terraform sends the values to MotherDuck and stores them in neither the plan nor the state\. Requires Terraform 1\.11 or later\.`),
		writeOnlyNote,
	},
	{
		"motherduck:index/secret:Secret",
		regexp.MustCompile(`Terraform cannot detect a change in (.*?) because it does not store them, so change`),
		"A change in ${1} alone does not update the secret, so change",
	},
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
	groups := []map[string]schema.PropertySpec{resource.InputProperties, resource.Properties}
	if resource.StateInputs != nil {
		groups = append(groups, resource.StateInputs.Properties)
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

func rewriteObject(object *schema.ObjectTypeSpec) {
	object.Description = forPulumi(object.Description)
	rewriteProperties(object.Properties)
}

func rewriteProperties(properties map[string]schema.PropertySpec) {
	for name, property := range properties {
		property.Description = forPulumi(property.Description)
		property.DeprecationMessage = forPulumi(property.DeprecationMessage)
		properties[name] = property
	}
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
