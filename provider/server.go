package motherduck

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf"
	pfbridge "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"
	"github.com/pulumi/pulumi/sdk/v3/go/common/diag"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/common/util/rpcutil/rpcerror"
	pulumirpc "github.com/pulumi/pulumi/sdk/v3/proto/go"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

// logSink receives log messages. The bridge does not export its own interface.
type logSink interface {
	Log(ctx context.Context, sev diag.Severity, urn resource.URN, msg string) error
	LogStatus(ctx context.Context, sev diag.Severity, urn resource.URN, msg string) error
}

// NewServer returns the provider server that the plugin runs.
//
// The bridge has two gaps for providers built on the Terraform Plugin
// Framework. It drops the state of an object when a create or update fails
// after MotherDuck changed something, and it ignores the customTimeouts
// resource option. NewServer closes both with a wrapper on each side of the
// bridge. pulumiServer sees the calls of the Pulumi engine, terraformServer
// sees the resulting calls to the Terraform provider, and they share an
// operation through the context.
func NewServer(ctx context.Context, sink logSink, packageSchema []byte) (pulumirpc.ResourceProviderServer, error) {
	return newServer(ctx, sink, packageSchema, nil)
}

// newServer lets tests put a layer between the bridge and the provider.
func newServer(ctx context.Context, sink logSink, packageSchema []byte,
	wrap func(tfprotov6.ProviderServer) tfprotov6.ProviderServer,
) (pulumirpc.ResourceProviderServer, error) {
	info := Provider()
	upstream, ok := info.P.(pf.ShimProvider)
	if !ok {
		return nil, fmt.Errorf("unexpected provider type %T", info.P)
	}
	info.P = &wrappedProvider{ShimProvider: upstream, messages: newMessages(info), wrap: wrap}
	server, err := pfbridge.NewProviderServer(ctx, sink, info, pfbridge.ProviderMetadata{PackageSchema: packageSchema})
	if err != nil {
		return nil, err
	}
	return &pulumiServer{ResourceProviderServer: server}, nil
}

type wrappedProvider struct {
	pf.ShimProvider
	messages *messages
	wrap     func(tfprotov6.ProviderServer) tfprotov6.ProviderServer
}

func (p *wrappedProvider) Server(ctx context.Context) (tfprotov6.ProviderServer, error) {
	server, err := p.ShimProvider.Server(ctx)
	if err != nil {
		return nil, err
	}
	if p.wrap != nil {
		server = p.wrap(server)
	}
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		return nil, err
	}
	types := map[string]tftypes.Type{}
	for name, schema := range schemas.ResourceSchemas {
		types[name] = schema.ValueType()
	}
	return &terraformServer{ProviderServer: server, messages: p.messages, types: types}, nil
}

// operation carries one create, update, or delete through the bridge.
type operation struct {
	name    string  // create, update, or delete
	timeout float64 // seconds, 0 when the program sets none

	// failures is set when the operation failed after MotherDuck changed
	// something. The bridge then sees a success and converts the state, and
	// pulumiServer reports the failure together with that state.
	failures []string
}

type operationKey struct{}

func startOperation(ctx context.Context, name string, timeout float64) (context.Context, *operation) {
	op := &operation{name: name, timeout: timeout}
	return context.WithValue(ctx, operationKey{}, op), op
}

type pulumiServer struct {
	pulumirpc.ResourceProviderServer
}

func (s *pulumiServer) Create(ctx context.Context, req *pulumirpc.CreateRequest) (*pulumirpc.CreateResponse, error) {
	ctx, op := startOperation(ctx, "create", req.GetTimeout())
	resp, err := s.ResourceProviderServer.Create(ctx, req)
	if len(op.failures) == 0 {
		return resp, err
	}
	if err != nil {
		return nil, errors.Join(errors.New(strings.Join(op.failures, "\n")), err)
	}
	op.failures[0] += "\n\nMotherDuck created the object with the ID " + fmt.Sprintf("%q", resp.GetId()) +
		" and Pulumi recorded it. The next `pulumi up` finishes this object instead of creating another one."
	return nil, partialFailure(resp.GetId(), resp.GetProperties(), op.failures)
}

func (s *pulumiServer) Update(ctx context.Context, req *pulumirpc.UpdateRequest) (*pulumirpc.UpdateResponse, error) {
	ctx, op := startOperation(ctx, "update", req.GetTimeout())
	resp, err := s.ResourceProviderServer.Update(ctx, req)
	if len(op.failures) == 0 {
		return resp, err
	}
	if err != nil {
		return nil, errors.Join(errors.New(strings.Join(op.failures, "\n")), err)
	}
	op.failures[0] += "\n\nMotherDuck applied part of this update and Pulumi recorded that part. " +
		"The next `pulumi up` applies the rest."
	return nil, partialFailure(req.GetId(), resp.GetProperties(), op.failures)
}

func (s *pulumiServer) Delete(ctx context.Context, req *pulumirpc.DeleteRequest) (*emptypb.Empty, error) {
	ctx, _ = startOperation(ctx, "delete", req.GetTimeout())
	return s.ResourceProviderServer.Delete(ctx, req)
}

// partialFailure is the error that makes the engine keep a resource in the
// state and continue with an update on the next run.
func partialFailure(id string, properties *structpb.Struct, reasons []string) error {
	return rpcerror.WithDetails(rpcerror.New(codes.Unknown, reasons[0]),
		&pulumirpc.ErrorResourceInitFailed{Id: id, Properties: properties, Reasons: reasons})
}

// startsOver lists the resources whose failed create must not be continued. A
// Flight run that failed is finished. The next update has to start a new run.
var startsOver = []string{"motherduck_flight_run"}

type terraformServer struct {
	tfprotov6.ProviderServer
	messages *messages
	types    map[string]tftypes.Type
}

func (s *terraformServer) ApplyResourceChange(ctx context.Context, req *tfprotov6.ApplyResourceChangeRequest) (*tfprotov6.ApplyResourceChangeResponse, error) {
	op, _ := ctx.Value(operationKey{}).(*operation)
	typ := s.types[req.TypeName]
	if op == nil || typ == nil {
		resp, err := s.ProviderServer.ApplyResourceChange(ctx, req)
		if resp != nil {
			s.messages.rewrite(req.TypeName, resp.Diagnostics)
		}
		return resp, err
	}
	call, restore, err := withTimeout(op, typ, req)
	if err != nil {
		return nil, err
	}
	resp, err := s.ProviderServer.ApplyResourceChange(ctx, call)
	if err != nil || resp == nil {
		return resp, err
	}
	if resp.NewState, err = restore(resp.NewState); err != nil {
		return nil, err
	}
	if op.name != "delete" && hasError(resp.Diagnostics) && !slices.Contains(startsOver, req.TypeName) {
		if state := s.changedState(ctx, op, typ, req, resp); state != nil {
			s.messages.rewrite(req.TypeName, resp.Diagnostics)
			resp.NewState = state
			resp.Diagnostics, op.failures = splitErrors(resp.Diagnostics)
			return resp, nil
		}
	}
	s.messages.rewrite(req.TypeName, resp.Diagnostics)
	return resp, nil
}

// changedState returns the state to record after a failure, or nil when
// MotherDuck changed nothing that the provider knows of.
func (s *terraformServer) changedState(ctx context.Context, op *operation, typ tftypes.Type,
	req *tfprotov6.ApplyResourceChangeRequest, resp *tfprotov6.ApplyResourceChangeResponse,
) *tfprotov6.DynamicValue {
	if resp.NewState == nil {
		return nil
	}
	state, err := resp.NewState.Unmarshal(typ)
	if err != nil || state.IsNull() || !hasID(state) {
		return nil
	}
	if op.name == "update" {
		prior, err := req.PriorState.Unmarshal(typ)
		if err != nil || prior.Equal(state) {
			return nil
		}
	}
	// A failed create can leave values unknown. The bridge cannot store those.
	state, err = tftypes.Transform(state, func(_ *tftypes.AttributePath, v tftypes.Value) (tftypes.Value, error) {
		if !v.IsKnown() {
			return tftypes.NewValue(v.Type(), nil), nil
		}
		return v, nil
	})
	if err != nil {
		return nil
	}
	if op.name == "create" && slices.Contains(deleteBeforeReplace, req.TypeName) {
		if state, err = fillFromPlan(typ, state, req.PlannedState); err != nil {
			return nil
		}
	}
	known, err := tfprotov6.NewDynamicValue(typ, state)
	if err != nil {
		return nil
	}
	if op.name == "create" {
		// After a create the provider often knows no more than the ID. Read the
		// object once, so that the next update sends only what is missing.
		read, err := s.ProviderServer.ReadResource(ctx, &tfprotov6.ReadResourceRequest{
			TypeName: req.TypeName, CurrentState: &known, Private: resp.Private,
		})
		if err == nil && !hasError(read.Diagnostics) && read.NewState != nil {
			if value, err := read.NewState.Unmarshal(typ); err == nil && hasID(value) && value.IsFullyKnown() {
				resp.Private = read.Private
				return read.NewState
			}
		}
	}
	return &known
}

// fillFromPlan completes the state of an object that MotherDuck identifies by
// name or by grant. Later updates and deletes need that name, and one statement
// created the object with everything in the plan. Objects with a generated ID
// are left alone, because their missing values can be steps that did not run.
func fillFromPlan(typ tftypes.Type, state tftypes.Value, plan *tfprotov6.DynamicValue) (tftypes.Value, error) {
	planned, err := plan.Unmarshal(typ)
	if err != nil {
		return state, err
	}
	var values, desired map[string]tftypes.Value
	if err := errors.Join(state.As(&values), planned.As(&desired)); err != nil {
		return state, err
	}
	for name, value := range desired {
		if values[name].IsNull() && value.IsFullyKnown() {
			values[name] = value
		}
	}
	return tftypes.NewValue(typ, values), nil
}

func hasID(state tftypes.Value) bool {
	var attributes map[string]tftypes.Value
	if state.IsNull() || state.As(&attributes) != nil {
		return false
	}
	var id string
	value := attributes["id"]
	return value.IsKnown() && !value.IsNull() && value.As(&id) == nil && id != ""
}

// withTimeout passes the customTimeouts resource option to the resources that
// take a timeout. The option belongs to the program and not to the object, so
// restore takes it out of the state again.
func withTimeout(op *operation, typ tftypes.Type, req *tfprotov6.ApplyResourceChangeRequest) (
	*tfprotov6.ApplyResourceChangeRequest, func(*tfprotov6.DynamicValue) (*tfprotov6.DynamicValue, error), error,
) {
	unchanged := func(state *tfprotov6.DynamicValue) (*tfprotov6.DynamicValue, error) { return state, nil }
	object, ok := typ.(tftypes.Object)
	if !ok || op.timeout <= 0 {
		return req, unchanged, nil
	}
	timeouts, ok := object.AttributeTypes["timeouts"].(tftypes.Object)
	if !ok || timeouts.AttributeTypes[op.name] == nil {
		return req, unchanged, nil
	}
	values := map[string]tftypes.Value{}
	for name, attribute := range timeouts.AttributeTypes {
		values[name] = tftypes.NewValue(attribute, nil)
	}
	values[op.name] = tftypes.NewValue(tftypes.String, fmt.Sprintf("%gs", op.timeout))

	call := *req
	var err error
	if op.name == "delete" {
		call.PriorState, err = setTimeouts(req.PriorState, object, tftypes.NewValue(timeouts, values))
	} else {
		call.PlannedState, err = setTimeouts(req.PlannedState, object, tftypes.NewValue(timeouts, values))
	}
	if err != nil {
		return nil, nil, err
	}
	return &call, func(state *tfprotov6.DynamicValue) (*tfprotov6.DynamicValue, error) {
		return setTimeouts(state, object, tftypes.NewValue(timeouts, nil))
	}, nil
}

func setTimeouts(state *tfprotov6.DynamicValue, typ tftypes.Object, timeouts tftypes.Value) (*tfprotov6.DynamicValue, error) {
	if state == nil {
		return nil, nil
	}
	value, err := state.Unmarshal(typ)
	if err != nil || value.IsNull() {
		return state, err
	}
	var attributes map[string]tftypes.Value
	if err := value.As(&attributes); err != nil {
		return nil, err
	}
	attributes["timeouts"] = timeouts
	updated, err := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, attributes))
	return &updated, err
}

func hasError(diagnostics []*tfprotov6.Diagnostic) bool {
	return slices.ContainsFunc(diagnostics, isError)
}

func isError(d *tfprotov6.Diagnostic) bool { return d.Severity == tfprotov6.DiagnosticSeverityError }

func splitErrors(diagnostics []*tfprotov6.Diagnostic) (rest []*tfprotov6.Diagnostic, failures []string) {
	for _, d := range diagnostics {
		if isError(d) {
			failures = append(failures, d.Summary+": "+d.Detail)
		} else {
			rest = append(rest, d)
		}
	}
	return rest, failures
}

func (s *terraformServer) ValidateProviderConfig(ctx context.Context, req *tfprotov6.ValidateProviderConfigRequest) (*tfprotov6.ValidateProviderConfigResponse, error) {
	resp, err := s.ProviderServer.ValidateProviderConfig(ctx, req)
	if resp != nil {
		s.messages.rewriteText("", resp.Diagnostics)
	}
	return resp, err
}

func (s *terraformServer) ConfigureProvider(ctx context.Context, req *tfprotov6.ConfigureProviderRequest) (*tfprotov6.ConfigureProviderResponse, error) {
	resp, err := s.ProviderServer.ConfigureProvider(ctx, req)
	if resp != nil {
		s.messages.rewriteText("", resp.Diagnostics)
	}
	return resp, err
}

func (s *terraformServer) ValidateResourceConfig(ctx context.Context, req *tfprotov6.ValidateResourceConfigRequest) (*tfprotov6.ValidateResourceConfigResponse, error) {
	resp, err := s.ProviderServer.ValidateResourceConfig(ctx, req)
	if resp != nil {
		s.messages.rewriteText(req.TypeName, resp.Diagnostics)
	}
	return resp, err
}

func (s *terraformServer) ValidateDataResourceConfig(ctx context.Context, req *tfprotov6.ValidateDataResourceConfigRequest) (*tfprotov6.ValidateDataResourceConfigResponse, error) {
	resp, err := s.ProviderServer.ValidateDataResourceConfig(ctx, req)
	if resp != nil {
		s.messages.rewriteText(req.TypeName, resp.Diagnostics)
	}
	return resp, err
}

func (s *terraformServer) UpgradeResourceState(ctx context.Context, req *tfprotov6.UpgradeResourceStateRequest) (*tfprotov6.UpgradeResourceStateResponse, error) {
	resp, err := s.ProviderServer.UpgradeResourceState(ctx, req)
	if resp != nil {
		s.messages.rewrite(req.TypeName, resp.Diagnostics)
	}
	return resp, err
}

func (s *terraformServer) ReadResource(ctx context.Context, req *tfprotov6.ReadResourceRequest) (*tfprotov6.ReadResourceResponse, error) {
	resp, err := s.ProviderServer.ReadResource(ctx, req)
	if resp != nil {
		s.messages.rewrite(req.TypeName, resp.Diagnostics)
	}
	return resp, err
}

func (s *terraformServer) PlanResourceChange(ctx context.Context, req *tfprotov6.PlanResourceChangeRequest) (*tfprotov6.PlanResourceChangeResponse, error) {
	resp, err := s.ProviderServer.PlanResourceChange(ctx, req)
	if resp != nil {
		s.messages.rewrite(req.TypeName, resp.Diagnostics)
	}
	return resp, err
}

func (s *terraformServer) ImportResourceState(ctx context.Context, req *tfprotov6.ImportResourceStateRequest) (*tfprotov6.ImportResourceStateResponse, error) {
	resp, err := s.ProviderServer.ImportResourceState(ctx, req)
	if resp != nil {
		s.messages.rewrite(req.TypeName, resp.Diagnostics)
	}
	return resp, err
}

func (s *terraformServer) ReadDataSource(ctx context.Context, req *tfprotov6.ReadDataSourceRequest) (*tfprotov6.ReadDataSourceResponse, error) {
	resp, err := s.ProviderServer.ReadDataSource(ctx, req)
	if resp != nil {
		s.messages.rewrite(req.TypeName, resp.Diagnostics)
	}
	return resp, err
}
