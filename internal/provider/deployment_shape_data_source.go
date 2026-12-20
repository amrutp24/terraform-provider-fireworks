package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource                   = &DeploymentShapeDataSource{}
	_ datasource.DataSourceWithConfigure      = &DeploymentShapeDataSource{}
	_ datasource.DataSourceWithValidateConfig = &DeploymentShapeDataSource{}
)

func NewDeploymentShapeDataSource() datasource.DataSource {
	return &DeploymentShapeDataSource{}
}

// DeploymentShapeDataSource finds a validated deployment shape, either the
// best match for a base model or a named shape's latest validated version.
type DeploymentShapeDataSource struct {
	client *client.Client
}

type DeploymentShapeDataSourceModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	BaseModel        types.String `tfsdk:"base_model"`
	EnableAddons     types.Bool   `tfsdk:"enable_addons"`
	PresetType       types.String `tfsdk:"preset_type"`
	AcceleratorType  types.String `tfsdk:"accelerator_type"`
	Precision        types.String `tfsdk:"precision"`
	Version          types.String `tfsdk:"version"`
	DisplayName      types.String `tfsdk:"display_name"`
	AcceleratorCount types.Int64  `tfsdk:"accelerator_count"`
	Capabilities     types.List   `tfsdk:"capabilities"`
	MultiLoRA        types.Bool   `tfsdk:"multi_lora"`
}

func (d *DeploymentShapeDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_deployment_shape"
}

func (d *DeploymentShapeDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Finds a validated deployment shape. Set base_model to get the shapes Fireworks validated for that " +
			"model, optionally narrowed by preset_type, accelerator_type, precision or enable_addons; the first match " +
			"is returned, which with no filters is the shape \"default\" picks. Or set name to look up a known shape. " +
			"Pass version (or name) to fireworks_deployment's deployment_shape.",
		MarkdownDescription: "Finds a validated deployment shape. Set `base_model` to get the shapes Fireworks " +
			"validated for that model, optionally narrowed by `preset_type`, `accelerator_type`, `precision` or " +
			"`enable_addons`; the first match is returned, which with no filters is the shape `\"default\"` picks. " +
			"Or set `name` to look up a known shape. Pass `version` (or `name`) to `fireworks_deployment`'s " +
			"`deployment_shape`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Same as version.",
				Computed:    true,
			},
			"name": schema.StringAttribute{
				Description: "Shape name, e.g. accounts/fireworks/deploymentShapes/my-shape. Set it to look up that " +
					"shape; otherwise it is filled in from the match. Exactly one of name or base_model must be set.",
				Optional: true,
				Computed: true,
			},
			"base_model": schema.StringAttribute{
				Description: "Model to find a shape for, e.g. accounts/fireworks/models/llama-v3p1-8b-instruct. " +
					"Exactly one of name or base_model must be set.",
				Optional: true,
				Computed: true,
			},
			"enable_addons": schema.BoolAttribute{
				Description: "Only match shapes that can serve LoRA addons (multi-LoRA). Only with base_model.",
				Optional:    true,
			},
			"preset_type": schema.StringAttribute{
				Description: "Preset to match, e.g. MINIMAL, FAST, THROUGHPUT. With base_model it filters the matches.",
				Optional:    true,
				Computed:    true,
			},
			"accelerator_type": schema.StringAttribute{
				Description: "GPU type, e.g. NVIDIA_H100_80GB. With base_model it filters the matches.",
				Optional:    true,
				Computed:    true,
			},
			"precision": schema.StringAttribute{
				Description: "Serving precision, e.g. FP8, FP16, BF16. With base_model it filters the matches.",
				Optional:    true,
				Computed:    true,
			},
			"version": schema.StringAttribute{
				Description: "Latest validated shape version, e.g. accounts/fireworks/deploymentShapes/my-shape/versions/abc. " +
					"Pass it to deployment_shape to pin this exact version.",
				Computed: true,
			},
			"display_name": schema.StringAttribute{
				Description: "Human-readable name.",
				Computed:    true,
			},
			"accelerator_count": schema.Int64Attribute{
				Description: "GPUs per replica.",
				Computed:    true,
			},
			"capabilities": schema.ListAttribute{
				Description: "Capabilities of the version, e.g. MULTI_LORA.",
				ElementType: types.StringType,
				Computed:    true,
			},
			"multi_lora": schema.BoolAttribute{
				Description: "Whether the version can serve LoRA addons.",
				Computed:    true,
			},
		},
	}
}

func (d *DeploymentShapeDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T.", req.ProviderData),
		)
		return
	}
	d.client = c
}

func (d *DeploymentShapeDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var data DeploymentShapeDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.Name.IsUnknown() || data.BaseModel.IsUnknown() {
		return
	}
	if data.Name.IsNull() == data.BaseModel.IsNull() {
		resp.Diagnostics.AddError(
			"Invalid deployment shape lookup",
			"Exactly one of name or base_model must be set.",
		)
		return
	}
	if !data.Name.IsNull() {
		filters := map[string]bool{
			"enable_addons":    !data.EnableAddons.IsNull(),
			"preset_type":      !data.PresetType.IsNull(),
			"accelerator_type": !data.AcceleratorType.IsNull(),
			"precision":        !data.Precision.IsNull(),
		}
		for attr, set := range filters {
			if set {
				resp.Diagnostics.AddAttributeError(
					path.Root(attr),
					"Filter used with name",
					fmt.Sprintf("%s only filters a base_model lookup; it can't be combined with name.", attr),
				)
			}
		}
	}
}

func (d *DeploymentShapeDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data DeploymentShapeDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var version *client.DeploymentShapeVersion
	if !data.Name.IsNull() {
		shape, err := d.client.GetDeploymentShape(ctx, data.Name.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error reading deployment shape", err.Error())
			return
		}
		version, err = d.client.LatestValidatedShapeVersion(ctx, data.Name.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error reading deployment shape versions", err.Error())
			return
		}
		// The shape itself is authoritative for its current settings.
		version.Snapshot = *shape
	} else {
		var err error
		version, err = d.match(ctx, data)
		if err != nil {
			resp.Diagnostics.AddError("No matching deployment shape", err.Error())
			return
		}
	}

	s := version.Snapshot
	data.ID = types.StringValue(version.Name)
	data.Version = types.StringValue(version.Name)
	data.Name = types.StringValue(shapeNameFromVersion(version.Name))
	data.BaseModel = stringOrNull(s.BaseModel)
	data.DisplayName = stringOrNull(s.DisplayName)
	data.PresetType = stringOrNull(s.PresetType)
	data.AcceleratorType = stringOrNull(s.AcceleratorType)
	data.AcceleratorCount = int64OrNull(s.AcceleratorCount)
	data.Precision = stringOrNull(s.Precision)
	data.MultiLoRA = types.BoolValue(slices.Contains(version.Capabilities, client.CapabilityMultiLoRA))
	caps, diags := types.ListValueFrom(ctx, types.StringType, nonNil(version.Capabilities))
	resp.Diagnostics.Append(diags...)
	data.Capabilities = caps

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// match asks the API for the shapes validated for the base model and returns
// the first that passes the optional filters. The API's order is kept, so with
// no filters this is the shape "default" resolves to.
func (d *DeploymentShapeDataSource) match(ctx context.Context, data DeploymentShapeDataSourceModel) (*client.DeploymentShapeVersion, error) {
	model := data.BaseModel.ValueString()
	versions, err := d.client.MatchDeploymentShapeVersions(ctx, model, data.EnableAddons.ValueBool())
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		if data.EnableAddons.ValueBool() {
			return nil, fmt.Errorf("no validated shape for %s supports LoRA addons (enable_addons = true)", model)
		}
		return nil, fmt.Errorf("no validated shape found for %s", model)
	}

	matches := func(want types.String, got string) bool {
		return want.IsNull() || want.IsUnknown() || strings.EqualFold(want.ValueString(), got)
	}
	for i := range versions {
		s := versions[i].Snapshot
		if matches(data.PresetType, s.PresetType) && matches(data.AcceleratorType, s.AcceleratorType) &&
			matches(data.Precision, s.Precision) {
			return &versions[i], nil
		}
	}

	available := make([]string, 0, len(versions))
	for _, v := range versions {
		s := v.Snapshot
		count := int64(0)
		if s.AcceleratorCount != nil {
			count = *s.AcceleratorCount
		}
		available = append(available, fmt.Sprintf("%s (preset %s, %dx %s, %s)",
			shapeNameFromVersion(v.Name), s.PresetType, count, s.AcceleratorType, s.Precision))
	}
	return nil, fmt.Errorf("none of the validated shapes for %s match the filters. Available:\n  %s",
		model, strings.Join(available, "\n  "))
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
