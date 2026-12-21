package provider

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// createTimeout bounds how long we poll for a deployment to become READY.
const createTimeout = 30 * time.Minute

var (
	_ resource.Resource                   = &DeploymentResource{}
	_ resource.ResourceWithConfigure      = &DeploymentResource{}
	_ resource.ResourceWithImportState    = &DeploymentResource{}
	_ resource.ResourceWithValidateConfig = &DeploymentResource{}
)

func NewDeploymentResource() resource.Resource {
	return &DeploymentResource{}
}

// DeploymentResource manages a Fireworks on-demand GPU inference deployment.
type DeploymentResource struct {
	client *client.Client
}

type DeploymentResourceModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	BaseModel        types.String `tfsdk:"base_model"`
	DisplayName      types.String `tfsdk:"display_name"`
	Description      types.String `tfsdk:"description"`
	MinReplicaCount  types.Int64  `tfsdk:"min_replica_count"`
	MaxReplicaCount  types.Int64  `tfsdk:"max_replica_count"`
	AcceleratorType  types.String `tfsdk:"accelerator_type"`
	AcceleratorCount types.Int64  `tfsdk:"accelerator_count"`
	Precision        types.String `tfsdk:"precision"`
	Region           types.String `tfsdk:"region"`
	EnableAddons     types.Bool   `tfsdk:"enable_addons"`
	Annotations      types.Map    `tfsdk:"annotations"`
	Autoscaling      types.Object `tfsdk:"autoscaling_policy"`
	DeploymentShape  types.String `tfsdk:"deployment_shape"`
	ShapeVersion     types.String `tfsdk:"deployment_shape_version"`
	AcceptShapeless  types.Bool   `tfsdk:"accept_shapeless_risk"`
	WaitForReady     types.Bool   `tfsdk:"wait_for_ready"`
	State            types.String `tfsdk:"state"`
	CreateTime       types.String `tfsdk:"create_time"`
}

func (r *DeploymentResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_deployment"
}

func (r *DeploymentResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An on-demand GPU inference deployment. Billed per GPU-minute while replicas are running; " +
			"set min_replica_count = 0 to allow scale-to-zero.",
		MarkdownDescription: "An on-demand GPU inference deployment. Billed per GPU-minute while replicas are " +
			"running; set `min_replica_count = 0` to allow scale-to-zero.\n\n" +
			"~> Creating deployments requires a payment method on the Fireworks account; " +
			"the API returns `HTTP 400: payment method is required` otherwise.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Deployment ID (last segment of the resource name).",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Full resource name, e.g. accounts/my-account/deployments/abc123.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"base_model": schema.StringAttribute{
				Description: "Model to deploy, e.g. accounts/fireworks/models/llama-v3p1-8b-instruct.",
				Required:    true,
			},
			"display_name": schema.StringAttribute{
				Description: "Human-readable name (max 64 characters).",
				Optional:    true,
			},
			"description": schema.StringAttribute{
				Description: "Description of the deployment.",
				Optional:    true,
			},
			"min_replica_count": schema.Int64Attribute{
				Description: "Minimum replicas. 0 enables scale-to-zero. API default: 0.",
				Optional:    true,
				Computed:    true,
			},
			"max_replica_count": schema.Int64Attribute{
				Description: "Maximum replicas for autoscaling. API default: max(min_replica_count, 1).",
				Optional:    true,
				Computed:    true,
			},
			"accelerator_type": schema.StringAttribute{
				Description: "GPU type, e.g. NVIDIA_A100_80GB, NVIDIA_H100_80GB, NVIDIA_H200_141GB, AMD_MI300X_192GB.",
				Optional:    true,
				Computed:    true,
			},
			"accelerator_count": schema.Int64Attribute{
				Description: "GPUs per replica.",
				Optional:    true,
				Computed:    true,
			},
			"precision": schema.StringAttribute{
				Description: "Model serving precision, e.g. FP16, FP8, BF16, NF4.",
				Optional:    true,
				Computed:    true,
			},
			"region": schema.StringAttribute{
				Description: "Placement region, e.g. US_IOWA_1, EU_FRANKFURT_1. Null when the API doesn't pin one.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"deployment_shape": schema.StringAttribute{
				Description: "Deployment shape name or version, e.g. accounts/fireworks/deploymentShapes/my-shape, or " +
					"\"default\" to let Fireworks pick a validated shape for the base model. The fireworks_deployment_shape " +
					"data source finds one. Defaults to \"default\" unless accept_shapeless_risk is true. \"default\" is " +
					"only accepted when the deployment is created.",
				MarkdownDescription: "Deployment shape name or version, e.g. `accounts/fireworks/deploymentShapes/my-shape`, " +
					"or `\"default\"` to let Fireworks pick a validated shape for the base model. The " +
					"`fireworks_deployment_shape` data source finds one. Defaults to `\"default\"` unless " +
					"`accept_shapeless_risk` is true. `\"default\"` is only accepted when the deployment is created.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"deployment_shape_version": schema.StringAttribute{
				Description: "Shape version the API resolved deployment_shape to.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					shapeVersionPlanModifier{},
				},
			},
			"accept_shapeless_risk": schema.BoolAttribute{
				Description: "Create the deployment without a shape. Requires accelerator_type and can't be combined " +
					"with deployment_shape. Only used when the deployment is created. Defaults to false.",
				MarkdownDescription: "Create the deployment without a shape. Requires `accelerator_type` and can't be " +
					"combined with `deployment_shape`. Only used when the deployment is created. Defaults to `false`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"enable_addons": schema.BoolAttribute{
				Description: "Whether LoRA adapters can be loaded onto this deployment (multi-LoRA). " +
					"FP8 and FP4 precisions don't support addons; use BF16. API default: false.",
				MarkdownDescription: "Whether LoRA adapters can be loaded onto this deployment (multi-LoRA). " +
					"FP8 and FP4 precisions don't support addons; use BF16. API default: `false`.",
				Optional: true,
				Computed: true,
			},
			"annotations": schema.MapAttribute{
				Description: "Key-value annotations. Keys must start with \"custom/\"; other annotations on the " +
					"deployment are left alone.",
				MarkdownDescription: "Key-value annotations. Keys must start with `custom/`; other annotations on " +
					"the deployment are left alone.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"autoscaling_policy": autoscalingPolicyAttribute(),
			"wait_for_ready": schema.BoolAttribute{
				Description: "Whether to wait until the deployment reaches READY state. Defaults to true.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"state": schema.StringAttribute{
				Description: "Current deployment state (CREATING, READY, UPDATING, DELETING, FAILED).",
				Computed:    true,
			},
			"create_time": schema.StringAttribute{
				Description: "Creation timestamp (RFC 3339).",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *DeploymentResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T.", req.ProviderData),
		)
		return
	}
	r.client = c
}

// toAPI converts the Terraform model into the API request object.
func (m *DeploymentResourceModel) toAPI() *client.Deployment {
	dep := &client.Deployment{
		BaseModel:       m.BaseModel.ValueString(),
		DisplayName:     m.DisplayName.ValueString(),
		Description:     m.Description.ValueString(),
		AcceleratorType: m.AcceleratorType.ValueString(),
		Precision:       m.Precision.ValueString(),
	}
	if !m.MinReplicaCount.IsNull() && !m.MinReplicaCount.IsUnknown() {
		dep.MinReplicaCount = m.MinReplicaCount.ValueInt64Pointer()
	}
	if !m.MaxReplicaCount.IsNull() && !m.MaxReplicaCount.IsUnknown() {
		dep.MaxReplicaCount = m.MaxReplicaCount.ValueInt64Pointer()
	}
	if !m.AcceleratorCount.IsNull() && !m.AcceleratorCount.IsUnknown() {
		dep.AcceleratorCount = m.AcceleratorCount.ValueInt64Pointer()
	}
	if !m.EnableAddons.IsNull() && !m.EnableAddons.IsUnknown() {
		dep.EnableAddons = m.EnableAddons.ValueBoolPointer()
	}
	if !m.Annotations.IsNull() && !m.Annotations.IsUnknown() {
		dep.Annotations = annotationsToAPI(m.Annotations)
	}
	if !m.Region.IsNull() && m.Region.ValueString() != "" {
		dep.Placement = &client.Placement{Region: m.Region.ValueString()}
	}
	// Unknown (computed, not yet decided) optional strings must not be sent.
	if m.AcceleratorType.IsUnknown() {
		dep.AcceleratorType = ""
	}
	if m.Precision.IsUnknown() {
		dep.Precision = ""
	}
	return dep
}

// fromAPI writes API response fields back into the Terraform model.
func (m *DeploymentResourceModel) fromAPI(dep *client.Deployment) {
	m.ID = types.StringValue(client.ResourceID(dep.Name))
	m.Name = types.StringValue(dep.Name)
	m.BaseModel = types.StringValue(dep.BaseModel)
	m.State = types.StringValue(dep.State)
	m.CreateTime = types.StringValue(dep.CreateTime)

	// Optional attributes: only overwrite when the API reports a value, so a
	// config that omits them keeps null instead of flapping to "".
	if dep.DisplayName != "" || !m.DisplayName.IsNull() {
		m.DisplayName = stringOrNull(dep.DisplayName)
	}
	if dep.Description != "" || !m.Description.IsNull() {
		m.Description = stringOrNull(dep.Description)
	}

	// Optional+computed attributes always take the server's value.
	m.Region = regionFromAPI(dep.Placement)
	m.MinReplicaCount = int64OrNull(dep.MinReplicaCount)
	m.MaxReplicaCount = int64OrNull(dep.MaxReplicaCount)
	m.AcceleratorCount = int64OrNull(dep.AcceleratorCount)
	m.AcceleratorType = stringOrNull(dep.AcceleratorType)
	m.Precision = stringOrNull(dep.Precision)
	m.EnableAddons = boolOrFalse(dep.EnableAddons)
	m.Annotations = annotationsFromAPI(dep.Annotations, m.Annotations)

	// The API reports the resolved shape version, never "default" or the bare
	// shape name. Keep the configured value and expose the version separately;
	// after an import there is no configured value, so use the shape name.
	m.ShapeVersion = stringOrNull(dep.DeploymentShape)
	if m.DeploymentShape.IsNull() || m.DeploymentShape.IsUnknown() {
		m.DeploymentShape = stringOrNull(shapeNameFromVersion(dep.DeploymentShape))
	}
}

func annotationsToAPI(m types.Map) *map[string]string {
	out := map[string]string{}
	for k, v := range m.Elements() {
		if s, ok := v.(types.String); ok {
			out[k] = s.ValueString()
		}
	}
	return &out
}

// annotationsFromAPI keeps only custom/ keys, so annotations Fireworks adds
// itself never show up as drift. With none and nothing configured it stays
// null rather than an empty map.
func annotationsFromAPI(api *map[string]string, current types.Map) types.Map {
	custom := map[string]attr.Value{}
	if api != nil {
		for k, v := range *api {
			if strings.HasPrefix(k, client.CustomAnnotationPrefix) {
				custom[k] = types.StringValue(v)
			}
		}
	}
	if len(custom) == 0 && current.IsNull() {
		return types.MapNull(types.StringType)
	}
	return types.MapValueMust(types.StringType, custom)
}

// regionFromAPI treats REGION_UNSPECIFIED, which the API returns when no
// region was requested, as no region.
func regionFromAPI(p *client.Placement) types.String {
	if p == nil || p.Region == client.RegionUnspecified {
		return types.StringNull()
	}
	return stringOrNull(p.Region)
}

// shapeNameFromVersion strips the version from a shape version name:
// accounts/a/deploymentShapes/s/versions/v becomes accounts/a/deploymentShapes/s.
func shapeNameFromVersion(v string) string {
	if i := strings.Index(v, "/versions/"); i >= 0 {
		return v[:i]
	}
	return v
}

// boolOrFalse maps an absent bool to false.
func boolOrFalse(v *bool) types.Bool {
	return types.BoolValue(v != nil && *v)
}

func stringOrNull(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

func int64OrNull(v *int64) types.Int64 {
	if v == nil {
		return types.Int64Null()
	}
	return types.Int64Value(*v)
}

func (r *DeploymentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DeploymentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	shapeless := data.AcceptShapeless.ValueBool()
	in := data.toAPI()
	policy, diags := autoscalingPolicyToAPI(ctx, data.Autoscaling, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	in.AutoscalingPolicy = policy
	switch {
	case shapeless:
		data.DeploymentShape = types.StringNull()
	case data.DeploymentShape.IsNull() || data.DeploymentShape.IsUnknown():
		data.DeploymentShape = types.StringValue(client.DefaultDeploymentShape)
		in.DeploymentShape = client.DefaultDeploymentShape
	default:
		in.DeploymentShape = data.DeploymentShape.ValueString()
	}

	dep, err := r.client.CreateDeployment(ctx, in, client.CreateDeploymentOptions{AcceptShapelessRisk: shapeless})
	if err != nil {
		resp.Diagnostics.AddError("Error creating deployment", err.Error())
		return
	}

	id := client.ResourceID(dep.Name)
	if data.WaitForReady.ValueBool() {
		waitCtx, cancel := context.WithTimeout(ctx, createTimeout)
		defer cancel()
		dep, err = r.client.WaitForDeploymentReady(waitCtx, id)
		if err != nil {
			resp.Diagnostics.AddError(
				"Deployment did not become ready",
				fmt.Sprintf("Deployment %s was created but did not reach READY: %s. "+
					"It is now tracked in state; fix the issue and re-apply, or destroy it.", id, err),
			)
			// Fall through: still record what we know so the resource is tracked.
			dep = &client.Deployment{Name: fmt.Sprintf("accounts/-/deployments/%s", id)}
		}
	}

	data.fromAPI(dep)
	autoscaling, diags := autoscalingPolicyFromAPI(ctx, dep.AutoscalingPolicy, data.Autoscaling)
	resp.Diagnostics.Append(diags...)
	data.Autoscaling = autoscaling
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DeploymentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DeploymentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	dep, err := r.client.GetDeployment(ctx, data.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading deployment", err.Error())
		return
	}
	if dep.State == client.DeploymentStateDeleted {
		resp.State.RemoveResource(ctx)
		return
	}

	data.fromAPI(dep)
	autoscaling, diags := autoscalingPolicyFromAPI(ctx, dep.AutoscalingPolicy, data.Autoscaling)
	resp.Diagnostics.Append(diags...)
	data.Autoscaling = autoscaling
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DeploymentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DeploymentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state DeploymentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	in := data.toAPI()
	// Always send the complete policy: the docs don't say whether a PATCH
	// merges or replaces it, and the plan carries every field.
	policy, diags := autoscalingPolicyToAPI(ctx, data.Autoscaling, true)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	in.AutoscalingPolicy = policy
	// "default" only means something on create (the API rejects it on update),
	// so switching to it later keeps the current shape.
	if !data.DeploymentShape.Equal(state.DeploymentShape) && !data.DeploymentShape.IsNull() &&
		data.DeploymentShape.ValueString() != client.DefaultDeploymentShape {
		in.DeploymentShape = data.DeploymentShape.ValueString()
	}
	// Only send annotations when they change; removing them all sends an empty
	// map to clear them.
	in.Annotations = nil
	if !data.Annotations.Equal(state.Annotations) {
		in.Annotations = annotationsToAPI(data.Annotations)
	}
	dep, err := r.client.UpdateDeployment(ctx, id, in)
	if err != nil {
		resp.Diagnostics.AddError("Error updating deployment", err.Error())
		return
	}

	if data.WaitForReady.ValueBool() && dep.State != client.DeploymentStateReady {
		waitCtx, cancel := context.WithTimeout(ctx, createTimeout)
		defer cancel()
		dep, err = r.client.WaitForDeploymentReady(waitCtx, id)
		if err != nil {
			resp.Diagnostics.AddError("Deployment did not become ready after update", err.Error())
			return
		}
	}

	data.fromAPI(dep)
	autoscaling, diags := autoscalingPolicyFromAPI(ctx, dep.AutoscalingPolicy, data.Autoscaling)
	resp.Diagnostics.Append(diags...)
	data.Autoscaling = autoscaling
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DeploymentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DeploymentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := data.ID.ValueString()
	if err := r.client.DeleteDeployment(ctx, id); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting deployment", err.Error())
		return
	}

	waitCtx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()
	if err := r.client.WaitForDeploymentGone(waitCtx, id); err != nil {
		resp.Diagnostics.AddError("Error waiting for deployment deletion", err.Error())
	}
}

// ImportState sets the ID. accept_shapeless_risk only matters on create, so it
// is set to its default to avoid a no-op diff after import.
func (r *DeploymentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("accept_shapeless_risk"), false)...)
}

func (r *DeploymentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var shape, accelerator types.String
	var shapeless types.Bool
	var annotations types.Map
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("deployment_shape"), &shape)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("accelerator_type"), &accelerator)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("accept_shapeless_risk"), &shapeless)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("annotations"), &annotations)...)
	var autoscaling types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("autoscaling_policy"), &autoscaling)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateAutoscalingPolicy(ctx, autoscaling)...)
	// The API rejects other keys with 403; catch it at plan time instead.
	for k := range annotations.Elements() {
		if !strings.HasPrefix(k, client.CustomAnnotationPrefix) {
			resp.Diagnostics.AddAttributeError(
				path.Root("annotations").AtMapKey(k),
				"Invalid annotation key",
				fmt.Sprintf("Annotation key %q must start with %q.", k, client.CustomAnnotationPrefix),
			)
		}
	}
	if !shapeless.ValueBool() {
		return
	}
	if !shape.IsNull() && !shape.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("accept_shapeless_risk"),
			"Conflicting deployment shape settings",
			"accept_shapeless_risk = true can't be combined with deployment_shape.",
		)
	}
	// Without a shape the API needs the hardware spelled out.
	if accelerator.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("accelerator_type"),
			"Missing accelerator_type",
			"A shapeless deployment (accept_shapeless_risk = true) requires accelerator_type.",
		)
	}
}

// shapeVersionPlanModifier keeps deployment_shape_version from state unless
// deployment_shape changes, in which case the API will resolve a new version.
type shapeVersionPlanModifier struct{}

func (shapeVersionPlanModifier) Description(context.Context) string {
	return "Keeps the prior shape version unless deployment_shape changes."
}

func (m shapeVersionPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (shapeVersionPlanModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var planShape, stateShape types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("deployment_shape"), &planShape)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("deployment_shape"), &stateShape)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// An unknown shape here means it wasn't configured; its own plan modifier
	// keeps the state value, so it isn't changing. Switching to "default" on
	// an existing deployment doesn't change the shape either.
	if planShape.IsUnknown() || planShape.Equal(stateShape) ||
		planShape.ValueString() == client.DefaultDeploymentShape {
		resp.PlanValue = req.StateValue
	}
}
