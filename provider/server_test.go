package motherduck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/pulumi/pulumi/sdk/v3/go/common/diag"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/common/util/rpcutil/rpcerror"
	pulumirpc "github.com/pulumi/pulumi/sdk/v3/proto/go"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

type testSink struct{ t *testing.T }

func (s testSink) Log(_ context.Context, sev diag.Severity, _ resource.URN, msg string) error {
	s.t.Logf("%s: %s", sev, msg)
	return nil
}

func (s testSink) LogStatus(ctx context.Context, sev diag.Severity, urn resource.URN, msg string) error {
	return s.Log(ctx, sev, urn, msg)
}

// fakeMotherDuck answers applies and reads in place of MotherDuck. Planning
// and schemas still come from the real provider.
type fakeMotherDuck struct {
	tfprotov6.ProviderServer
	apply func(typ tftypes.Type, req *tfprotov6.ApplyResourceChangeRequest) map[string]tftypes.Value
	errs  []*tfprotov6.Diagnostic
	read  map[string]tftypes.Value // nil when reads fail too
	calls int
}

func (f *fakeMotherDuck) typeOf(name string) tftypes.Object {
	schemas, _ := f.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	return schemas.ResourceSchemas[name].ValueType().(tftypes.Object)
}

// value fills the attributes that are not set with null.
func value(typ tftypes.Object, set map[string]tftypes.Value) *tfprotov6.DynamicValue {
	all := map[string]tftypes.Value{}
	for name, attribute := range typ.AttributeTypes {
		all[name] = tftypes.NewValue(attribute, nil)
	}
	for name, v := range set {
		all[name] = v
	}
	encoded, err := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, all))
	if err != nil {
		panic(err)
	}
	return &encoded
}

func (f *fakeMotherDuck) ApplyResourceChange(_ context.Context, req *tfprotov6.ApplyResourceChangeRequest) (*tfprotov6.ApplyResourceChangeResponse, error) {
	f.calls++
	typ := f.typeOf(req.TypeName)
	resp := &tfprotov6.ApplyResourceChangeResponse{Diagnostics: f.errs}
	set := f.apply(typ, req)
	if set == nil {
		null, _ := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, nil))
		resp.NewState = &null
		return resp, nil
	}
	resp.NewState = value(typ, set)
	return resp, nil
}

func (f *fakeMotherDuck) ReadResource(_ context.Context, req *tfprotov6.ReadResourceRequest) (*tfprotov6.ReadResourceResponse, error) {
	if f.read == nil {
		return nil, errors.New("connection lost")
	}
	return &tfprotov6.ReadResourceResponse{NewState: value(f.typeOf(req.TypeName), f.read)}, nil
}

func str(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }

func failure(summary, detail string) []*tfprotov6.Diagnostic {
	return []*tfprotov6.Diagnostic{{Severity: tfprotov6.DiagnosticSeverityError, Summary: summary, Detail: detail}}
}

func startFake(t *testing.T, fake *fakeMotherDuck) pulumirpc.ResourceProviderServer {
	t.Helper()
	packageSchema, _ := readSchema(t)
	server, err := newServer(context.Background(), testSink{t}, packageSchema, func(s tfprotov6.ProviderServer) tfprotov6.ProviderServer {
		fake.ProviderServer = s
		return fake
	})
	if err != nil {
		t.Fatal(err)
	}
	startUpdate(t, server)
	return server
}

// startUpdate configures the provider, as the engine does for every update.
func startUpdate(t *testing.T, server pulumirpc.ResourceProviderServer) {
	t.Helper()
	config := object(t, map[string]any{"token": "not-a-token"})
	if _, err := server.Configure(context.Background(), &pulumirpc.ConfigureRequest{Args: config, AcceptSecrets: true}); err != nil {
		t.Fatal(err)
	}
}

func object(t *testing.T, values map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(values)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func initFailure(err error) *pulumirpc.ErrorResourceInitFailed {
	converted, ok := rpcerror.FromError(err)
	if !ok {
		return nil
	}
	for _, detail := range converted.Details() {
		if failed, ok := detail.(*pulumirpc.ErrorResourceInitFailed); ok {
			return failed
		}
	}
	return nil
}

const guideURN = "urn:pulumi:test::test::motherduck:index/guide:Guide::g"

// Names of Flights, Dives, and Guides are not unique, so a create that is lost
// after MotherDuck stored the object would be repeated as a duplicate.
func TestFailedCreateIsRecorded(t *testing.T) {
	const id = "0f6c9c1e-6c1f-4a35-9d5e-0d1f2a3b4c5d"
	inputs := map[string]any{"title": "Guide", "content": "text"}
	for _, tt := range []struct {
		name  string
		read  map[string]tftypes.Value
		title bool
	}{
		{"object can be read", map[string]tftypes.Value{"id": str(id), "title": str("Guide"), "content": str("text")}, true},
		{"object cannot be read", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeMotherDuck{
				read: tt.read, errs: failure("Unable to read MotherDuck Guide", "timeout"),
				apply: func(tftypes.Type, *tfprotov6.ApplyResourceChangeRequest) map[string]tftypes.Value {
					return map[string]tftypes.Value{"id": str(id), "topic": tftypes.NewValue(tftypes.String, tftypes.UnknownValue)}
				},
			}
			server := startFake(t, fake)
			_, err := server.Create(context.Background(), &pulumirpc.CreateRequest{Urn: guideURN, Properties: object(t, inputs)})
			failed := initFailure(err)
			if failed == nil {
				t.Fatalf("error does not carry the created object: %v", err)
			}
			if failed.GetId() != id || !strings.Contains(failed.GetReasons()[0], "timeout") {
				t.Errorf("recorded ID %q with reasons %q", failed.GetId(), failed.GetReasons())
			}
			if _, ok := failed.GetProperties().GetFields()["title"].GetKind().(*structpb.Value_StringValue); ok != tt.title {
				t.Errorf("title recorded = %t, want %t", ok, tt.title)
			}
			if fake.calls != 1 {
				t.Errorf("MotherDuck received %d creates, want 1", fake.calls)
			}

			// The engine diffs against the recorded state on the next run. A
			// replacement would create a second object.
			diff, err := server.Diff(context.Background(), &pulumirpc.DiffRequest{
				Id: id, Urn: guideURN, Olds: failed.GetProperties(), OldInputs: object(t, inputs), News: object(t, inputs),
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(diff.GetReplaces()) > 0 {
				t.Errorf("the next update replaces the object because of %v", diff.GetReplaces())
			}
		})
	}
}

// Deleting a database needs its name, so the name has to survive a create that
// reports nothing but the ID.
func TestFailedCreateKeepsTheName(t *testing.T) {
	server := startFake(t, &fakeMotherDuck{
		errs: failure("Unable to read MotherDuck database", "timeout"),
		apply: func(tftypes.Type, *tfprotov6.ApplyResourceChangeRequest) map[string]tftypes.Value {
			return map[string]tftypes.Value{"id": str("analytics")}
		},
	})
	urn, inputs := "urn:pulumi:test::test::motherduck:index/database:Database::db", map[string]any{"name": "analytics"}
	_, err := server.Create(context.Background(), &pulumirpc.CreateRequest{Urn: urn, Properties: object(t, inputs)})
	failed := initFailure(err)
	if failed == nil {
		t.Fatalf("error does not carry the created object: %v", err)
	}
	if got := failed.GetProperties().GetFields()["name"].GetStringValue(); got != "analytics" {
		t.Errorf("recorded name = %q, want analytics", got)
	}
	diff, err := server.Diff(context.Background(), &pulumirpc.DiffRequest{
		Id: "analytics", Urn: urn, Olds: failed.GetProperties(), OldInputs: object(t, inputs), News: object(t, inputs),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.GetReplaces()) > 0 {
		t.Errorf("the next update replaces the database because of %v", diff.GetReplaces())
	}
}

func TestFailuresThatAreNotRecorded(t *testing.T) {
	run := "urn:pulumi:test::test::motherduck:index/flightRun:FlightRun::r"
	for _, tt := range []struct {
		name, urn string
		inputs    map[string]any
		state     map[string]tftypes.Value
	}{
		{"nothing was created", guideURN, map[string]any{"title": "Guide", "content": "text"}, nil},
		{"a failed Flight run starts over", run, map[string]any{"flightId": "0f6c9c1e-6c1f-4a35-9d5e-0d1f2a3b4c5d"},
			map[string]tftypes.Value{"id": str("run")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := startFake(t, &fakeMotherDuck{errs: failure("Failed", "reason"),
				apply: func(tftypes.Type, *tfprotov6.ApplyResourceChangeRequest) map[string]tftypes.Value { return tt.state }})
			_, err := server.Create(context.Background(), &pulumirpc.CreateRequest{Urn: tt.urn, Properties: object(t, tt.inputs)})
			if err == nil || initFailure(err) != nil {
				t.Errorf("want a plain error, got %v", err)
			}
		})
	}
}

func TestFailedUpdateRecordsWhatChanged(t *testing.T) {
	for _, tt := range []struct {
		name, title string
		recorded    bool
	}{{"part was applied", "new", true}, {"nothing was applied", "old", false}} {
		t.Run(tt.name, func(t *testing.T) {
			server := startFake(t, &fakeMotherDuck{errs: failure("Failed", "reason"),
				apply: func(tftypes.Type, *tfprotov6.ApplyResourceChangeRequest) map[string]tftypes.Value {
					return map[string]tftypes.Value{"id": str("g"), "title": str(tt.title), "content": str("old")}
				}})
			olds := map[string]any{"id": "g", "title": "old", "content": "old", "__meta": fmt.Sprintf(`{"schema_version":"%d"}`,
				Provider().P.ResourcesMap().Get("motherduck_guide").SchemaVersion())}
			_, err := server.Update(context.Background(), &pulumirpc.UpdateRequest{
				Id: "g", Urn: guideURN, Olds: object(t, olds),
				OldInputs: object(t, map[string]any{"title": "old", "content": "old"}),
				News:      object(t, map[string]any{"title": "new", "content": "new"}),
			})
			failed := initFailure(err)
			if err == nil || (failed != nil) != tt.recorded {
				t.Fatalf("recorded = %t, want %t: %v", failed != nil, tt.recorded, err)
			}
			if failed != nil && failed.GetProperties().GetFields()["title"].GetStringValue() != "new" {
				t.Errorf("recorded properties are %v", failed.GetProperties())
			}
		})
	}
}

// The engine updates an object once more after a recorded failure, even when
// nothing is left to change. Role rejects every update, so that update used to
// fail on each run.
func TestUpdateWithoutChangesReadsTheObject(t *testing.T) {
	urn := "urn:pulumi:test::test::motherduck:index/role:Role::r"
	role := map[string]tftypes.Value{
		"id": str("readers"), "name": str("readers"), "role_type": str("custom"), "created_at": str("today"),
	}
	created := map[string]any{"id": "readers", "name": "readers", "roleType": "custom", "createdAt": "today",
		"__meta": fmt.Sprintf(`{"schema_version":"%d"}`, Provider().P.ResourcesMap().Get("motherduck_role").SchemaVersion())}
	for _, tt := range []struct {
		name    string
		read    map[string]tftypes.Value
		wantErr string
	}{
		{"object can be read", role, ""},
		{"object cannot be read", nil, "connection lost"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeMotherDuck{read: tt.read}
			server := startFake(t, fake)
			resp, err := server.Update(context.Background(), &pulumirpc.UpdateRequest{
				Id: "readers", Urn: urn, Olds: object(t, created),
				OldInputs: object(t, map[string]any{"name": "readers"}), News: object(t, map[string]any{"name": "readers"}),
			})
			if fake.calls != 0 {
				t.Errorf("MotherDuck received %d updates, want none", fake.calls)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := resp.GetProperties().GetFields()["name"].GetStringValue(); got != "readers" {
				t.Errorf("name = %q, want readers", got)
			}
		})
	}
}

// Interrupting an update has to end the call that is waiting for MotherDuck.
func TestCancelEndsARunningCall(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	api := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		once.Do(func() { close(started) })
		<-req.Context().Done()
	}))
	defer api.Close()

	packageSchema, _ := readSchema(t)
	server, err := newServer(context.Background(), testSink{t}, packageSchema, nil)
	if err != nil {
		t.Fatal(err)
	}
	config := object(t, map[string]any{"adminToken": "not-a-token", "apiBaseUrl": api.URL, "requestTimeoutSeconds": 60})
	if _, err := server.Configure(context.Background(), &pulumirpc.ConfigureRequest{Args: config, AcceptSecrets: true}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := server.Create(context.Background(), &pulumirpc.CreateRequest{
			Urn:        "urn:pulumi:test::test::motherduck:index/serviceAccount:ServiceAccount::a",
			Properties: object(t, map[string]any{"username": "svc_test"}),
		})
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("the create ended before it was cancelled: %v", err)
	}
	if _, err := server.Cancel(context.Background(), &emptypb.Empty{}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Error("the cancelled create reports success")
		}
	case <-time.After(20 * time.Second):
		api.CloseClientConnections()
		t.Fatal("the create goes on after the cancellation")
	}
}

// MotherDuck reports the kind of each resource that a Dive mounts. The provider
// rejects that value in a program, so an import must not suggest it.
// The engine deletes the old object last when the user forces a replacement or
// renames the resource in the program. For a grant that is the same object.
func TestDeleteKeepsWhatTheUpdateCreated(t *testing.T) {
	const id = "sales/user/bob"
	fake := &fakeMotherDuck{apply: func(_ tftypes.Type, req *tfprotov6.ApplyResourceChangeRequest) map[string]tftypes.Value {
		if planned, err := req.PlannedState.IsNull(); err != nil || planned {
			return nil
		}
		return map[string]tftypes.Value{"id": str(id), "share": str("sales"), "grantee_type": str("user"), "username": str("bob")}
	}}
	server := startFake(t, fake)
	ctx := context.Background()
	inputs := object(t, map[string]any{"share": "sales", "username": "bob", "granteeType": "user"})
	state := object(t, map[string]any{"id": id, "share": "sales", "username": "bob", "granteeType": "user"})
	create := &pulumirpc.CreateRequest{Urn: "urn:pulumi:t::t::motherduck:index/shareGrant:ShareGrant::new", Properties: inputs}
	remove := func(id string) int {
		t.Helper()
		before := fake.calls
		_, err := server.Delete(ctx, &pulumirpc.DeleteRequest{
			Urn: "urn:pulumi:t::t::motherduck:index/shareGrant:ShareGrant::old", Id: id, Properties: state,
		})
		if err != nil {
			t.Fatal(err)
		}
		return fake.calls - before
	}

	create.Preview = true
	if _, err := server.Create(ctx, create); err != nil {
		t.Fatal(err)
	}
	if remove(id) != 1 {
		t.Error("a previewed create kept the old grant")
	}
	create.Preview = false
	if _, err := server.Create(ctx, create); err != nil {
		t.Fatal(err)
	}
	if remove("Sales/user/Bob") != 0 {
		t.Error("the delete revoked the grant that the same update created")
	}
	if remove("sales/user/alice") != 1 {
		t.Error("another grant was not revoked")
	}
	// The next update can share the plugin process.
	startUpdate(t, server)
	if remove(id) != 1 {
		t.Error("a later update did not revoke the grant")
	}
}

// With replaceOnChanges the engine turns an update into a replacement and takes
// the order from this answer.
func TestDiffDeletesNamedObjectsFirst(t *testing.T) {
	server := startFake(t, &fakeMotherDuck{})
	for _, tt := range []struct {
		typ, token string
		want       bool
	}{
		{"motherduck_view", "motherduck:index/view:View", true},
		{"motherduck_dive", "motherduck:index/dive:Dive", false},
	} {
		token, want := tt.token, tt.want
		old, changed := map[string]any{"id": "db.main.v", "database": "db", "schema": "main", "name": "v", "query": "SELECT 1"}, "query"
		if !want {
			old, changed = map[string]any{"id": "9b0f2a7e-6f0c-4b52-9c0d-0d8f3c1f7a11", "title": "v", "content": "a"}, "content"
		}
		news := map[string]any{}
		for name, value := range old {
			if name != "id" {
				news[name] = value
			}
		}
		oldInputs := object(t, news)
		old["__meta"] = fmt.Sprintf(`{"schema_version":"%d"}`, Provider().P.ResourcesMap().Get(tt.typ).SchemaVersion())
		news[changed] = "SELECT 2"
		resp, err := server.Diff(context.Background(), &pulumirpc.DiffRequest{
			Urn: "urn:pulumi:t::t::" + token + "::x", Id: old["id"].(string),
			Olds: object(t, old), OldInputs: oldInputs, News: object(t, news),
		})
		if err != nil {
			t.Fatal(err)
		}
		if resp.Changes != pulumirpc.DiffResponse_DIFF_SOME || len(resp.Replaces) > 0 {
			t.Errorf("%s: expected an update, got %v", token, resp)
		}
		if resp.DeleteBeforeReplace != want {
			t.Errorf("%s: deleteBeforeReplace is %t", token, resp.DeleteBeforeReplace)
		}
	}
}

func TestImportLeavesOutReadOnlyValues(t *testing.T) {
	fake := &fakeMotherDuck{}
	server := startFake(t, fake)
	typ := fake.typeOf("motherduck_dive").AttributeTypes["required_resources"]
	mount := typ.(tftypes.List).ElementType
	fake.read = map[string]tftypes.Value{
		"id": str("0f6c9c1e-6c1f-4a35-9d5e-0d1f2a3b4c5d"), "title": str("Dive"), "content": str("text"),
		"required_resources": tftypes.NewValue(typ, []tftypes.Value{tftypes.NewValue(mount, map[string]tftypes.Value{
			"url": str("md:db"), "alias": str("db"), "resource_type": str("database"),
		})}),
	}
	urn := "urn:pulumi:test::test::motherduck:index/dive:Dive::d"
	resp, err := server.Read(context.Background(), &pulumirpc.ReadRequest{Id: "0f6c9c1e-6c1f-4a35-9d5e-0d1f2a3b4c5d", Urn: urn})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.GetProperties().String(), "resourceType") {
		t.Error("the state lost resourceType")
	}
	if inputs := resp.GetInputs().String(); strings.Contains(inputs, "resourceType") || !strings.Contains(inputs, "md:db") {
		t.Errorf("imported inputs are %s", inputs)
	}
	check, err := server.Check(context.Background(), &pulumirpc.CheckRequest{Urn: urn, News: resp.GetInputs()})
	if err != nil {
		t.Fatal(err)
	}
	if failures := check.GetFailures(); len(failures) > 0 {
		t.Errorf("the imported inputs are not valid: %v", failures)
	}
}

func TestCustomTimeouts(t *testing.T) {
	var got string
	timeout := func(typ tftypes.Type, state *tfprotov6.DynamicValue, operation string) string {
		v, err := state.Unmarshal(typ)
		if err != nil {
			t.Fatal(err)
		}
		var attributes, timeouts map[string]tftypes.Value
		_ = v.As(&attributes)
		if attributes["timeouts"].IsNull() || attributes["timeouts"].As(&timeouts) != nil {
			return ""
		}
		var s string
		_ = timeouts[operation].As(&s)
		return s
	}
	fake := &fakeMotherDuck{}
	fake.apply = func(typ tftypes.Type, req *tfprotov6.ApplyResourceChangeRequest) map[string]tftypes.Value {
		if prior, _ := req.PriorState.Unmarshal(typ); !prior.IsNull() {
			got = timeout(typ, req.PriorState, "delete")
			return nil
		}
		got = timeout(typ, req.PlannedState, "create")
		planned, _ := req.PlannedState.Unmarshal(typ)
		var attributes map[string]tftypes.Value
		_ = planned.As(&attributes)
		return map[string]tftypes.Value{"id": str("db"), "name": str("db"), "timeouts": attributes["timeouts"]}
	}
	server := startFake(t, fake)
	urn := "urn:pulumi:test::test::motherduck:index/database:Database::db"
	created, err := server.Create(context.Background(), &pulumirpc.CreateRequest{
		Urn: urn, Properties: object(t, map[string]any{"name": "db"}), Timeout: 1080000})
	if err != nil {
		t.Fatal(err)
	}
	if got != "1080000s" {
		t.Errorf("create timeout = %q, want 1080000s", got)
	}
	if v := created.GetProperties().GetFields()["timeouts"]; v != nil && v.GetStructValue() != nil {
		t.Errorf("the timeout was recorded in the state: %v", v)
	}
	startUpdate(t, server)
	if _, err := server.Delete(context.Background(), &pulumirpc.DeleteRequest{
		Id: "db", Urn: urn, Properties: created.GetProperties(), Timeout: 90}); err != nil {
		t.Fatal(err)
	}
	if got != "90s" {
		t.Errorf("delete timeout = %q, want 90s", got)
	}
}

func TestTranslateMessages(t *testing.T) {
	m := newMessages(Provider())
	for _, tt := range []struct{ typ, in, want string }{
		{"motherduck_table", "The live table has the primary key [id]. Run `terraform plan` again so that the plan replaces the table, or change `primary_key` to match.",
			"The live table has the primary key [id]. Run `pulumi refresh`, then `pulumi up` so that it replaces the table, or change `primaryKeys` to match."},
		{"motherduck_schema", "To manage the existing schema with Terraform, import it with the ID \"a.b\" (in an `import` block or with `terraform import`).",
			"To manage the existing schema with Pulumi, import it with the ID \"a.b\" with `pulumi import`."},
		{"motherduck_schema", "Reference that resource (for example `motherduck_database.<name>.name`) so that Terraform creates it.",
			"Reference that resource (for example `database.name`) so that Pulumi creates it."},
		{"motherduck_flight_run", "Inspect logs with the sensitive motherduck_flight_logs data source.",
			"Inspect logs with the sensitive getFlightLogs function."},
		{"motherduck_database", "Set its `source_database` to the name.", "Set its `sourceDatabase` to the name."},
		{"motherduck_database", "`iceberg` requires `default_schema`.", "`iceberg` requires `defaultSchema`."},
		{"motherduck_duckling_config", "MotherDuck Pulse instances do not support cooldown_seconds. Remove read_write_cooldown_seconds or choose a non-Pulse read_write_instance_size.",
			"MotherDuck Pulse instances do not support a cooldown. Remove `readWriteCooldownSeconds` or choose a non-Pulse `readWriteInstanceSize`."},
		// Names of the user's own objects stay as they are.
		{"motherduck_view", `Catalog Error: Table "motherduck_share" or my_table or terraform_state does not exist`,
			`Catalog Error: Table "motherduck_share" or my_table or terraform_state does not exist`},
	} {
		if got := m.translate(tt.typ, tt.in); got != tt.want {
			t.Errorf("translate(%q)\n got %q\nwant %q", tt.in, got, tt.want)
		}
	}

	path := tftypes.NewAttributePath().WithAttributeName("iceberg").WithAttributeName("endpoint_type")
	nested := []*tfprotov6.Diagnostic{{Attribute: path, Detail: "Invalid."}}
	m.rewrite("motherduck_database", nested)
	if want := "Property `iceberg.endpointType`: Invalid."; nested[0].Detail != want {
		t.Errorf("nested property\n got %q\nwant %q", nested[0].Detail, want)
	}
}

// TestMessagesNamePulumi translates every string in the upstream provider, so
// that new wording is noticed when the upstream version changes.
func TestMessagesNamePulumi(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-json", "github.com/motherduckdb/terraform-provider-motherduck").Output()
	if err != nil {
		t.Fatal(err)
	}
	var module struct{ Dir string }
	if err := json.Unmarshal(out, &module); err != nil {
		t.Fatal(err)
	}
	m := newMessages(Provider())
	leftover := regexp.MustCompile(`[Tt]erraform|\bmotherduck_[a-z_]+|\blifecycle\b|\bprecondition\b|\bimport. block\b`)
	// Not messages: identifiers, the user agent, SQL settings, and schema
	// descriptions, which docs.go covers.
	ignored := regexp.MustCompile(`^\S*$|^terraform-provider-|^SET `)
	// SQL, and messages about inputs that this package never sends.
	notProse := regexp.MustCompile(`^\S*$|::VARCHAR|:= |ORDER BY|SELECT|^catalog Guide|Guide reference filters|^reference_type |run_finished_ts|MD_LIST_FLIGHT_RUNS|^token_type must|ALTER |FROM |WHERE|^[a-z_]+ [<>=]+|^lower\(|^SHOW SECURE VIEWS`)
	count := 0
	err = filepath.WalkDir(filepath.Join(module.Dir, "internal"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(filepath.ToSlash(path), "/dev/") {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if field, ok := node.(*ast.KeyValueExpr); ok {
				if key, ok := field.Key.(*ast.Ident); ok && regexp.MustCompile(`(?i)description$|^DeprecationMessage$|^deprecation$`).MatchString(key.Name) {
					return false
				}
			}
			expr, ok := node.(ast.Expr)
			if !ok {
				return true
			}
			text, literal := joinStrings(expr)
			if !literal {
				return true
			}
			count++
			if match := bareProperty(m, text); match != "" && !notProse.MatchString(text) {
				t.Errorf("%s names %s without backticks, add it to messageEdits: %s", fset.Position(node.Pos()), match, text)
			}
			if got := m.translate("", text); !ignored.MatchString(text) {
				if match := leftover.FindString(got); match != "" {
					t.Errorf("%s still says %q: %s", fset.Position(node.Pos()), match, got)
				}
			}
			return false
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count < 500 {
		t.Errorf("found only %d strings in the upstream provider", count)
	}
}

// bareProperty finds a property name that the translated text still has outside
// of backticks. Those stay in Terraform spelling.
func bareProperty(m *messages, text string) string {
	bare := codeSpan.ReplaceAllString(m.translate("", text), "")
	for _, name := range snakeCase.FindAllString(bare, -1) {
		if m.property("", name) != name {
			return name
		}
	}
	return ""
}

// joinStrings evaluates a string literal or a concatenation that contains one.
func joinStrings(expr ast.Expr) (string, bool) {
	switch expr := expr.(type) {
	case *ast.BasicLit:
		text, err := strconv.Unquote(expr.Value)
		return text, expr.Kind == token.STRING && err == nil
	case *ast.BinaryExpr:
		left, leftOK := joinStrings(expr.X)
		right, rightOK := joinStrings(expr.Y)
		if expr.Op != token.ADD || (!leftOK && !rightOK) {
			return "", false
		}
		return left + right, true
	}
	return "X", false
}
