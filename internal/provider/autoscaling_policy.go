package provider

import (
	"context"
	"fmt"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// Limits the API enforces, checked at plan time so a bad value doesn't fail
// halfway through an apply.
const (
	maxScaleWindowSeconds      = 3600   // scale_up_window, scale_down_window
	minScaleToZeroSeconds      = 300    // scale_to_zero_window
	minScheduleDurationSeconds = 300    // scaling_schedules.duration
	maxScheduleDurationSeconds = 604800 // 7 days
	maxScalingSchedules        = 5
	minDefaultLoadTarget       = 0.3
	maxDefaultLoadTarget       = 0.9
)

type autoscalingPolicyModel struct {
	ScaleUpWindow     durationValue `tfsdk:"scale_up_window"`
	ScaleDownWindow   durationValue `tfsdk:"scale_down_window"`
	ScaleToZeroWindow durationValue `tfsdk:"scale_to_zero_window"`
	LoadTargets       types.Map     `tfsdk:"load_targets"`
	ScalingSchedules  types.Map     `tfsdk:"scaling_schedules"`
}

type scalingScheduleModel struct {
	MinReplicaCount types.Int64   `tfsdk:"min_replica_count"`
	Schedule        types.String  `tfsdk:"schedule"`
	Duration        durationValue `tfsdk:"duration"`
	Timezone        types.String  `tfsdk:"timezone"`
	Description     types.String  `tfsdk:"description"`
	Disabled        types.Bool    `tfsdk:"disabled"`
}

var scalingScheduleAttrTypes = map[string]attr.Type{
	"min_replica_count": types.Int64Type,
	"schedule":          types.StringType,
	"duration":          durationType{},
	"timezone":          types.StringType,
	"description":       types.StringType,
	"disabled":          types.BoolType,
}

var scalingScheduleObjectType = types.ObjectType{AttrTypes: scalingScheduleAttrTypes}

var autoscalingPolicyAttrTypes = map[string]attr.Type{
	"scale_up_window":      durationType{},
	"scale_down_window":    durationType{},
	"scale_to_zero_window": durationType{},
	"load_targets":         types.MapType{ElemType: types.Float64Type},
	"scaling_schedules":    types.MapType{ElemType: scalingScheduleObjectType},
}

func autoscalingPolicyAttribute() schema.SingleNestedAttribute {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}

	return schema.SingleNestedAttribute{
		Description: "How the deployment scales between min_replica_count and max_replica_count. Unset fields " +
			"keep the API's defaults. Durations are written like \"30s\", \"10m\" or \"1h\", in whole seconds.",
		MarkdownDescription: "How the deployment scales between `min_replica_count` and `max_replica_count`. " +
			"Unset fields keep the API's defaults. Durations are written like `\"30s\"`, `\"10m\"` or `\"1h\"`, " +
			"in whole seconds.",
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: map[string]schema.Attribute{
			"scale_up_window": schema.StringAttribute{
				CustomType:    durationType{},
				Description:   "How long a higher replica count must be recommended before it applies. At most 1h. API default: 30s.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keep,
			},
			"scale_down_window": schema.StringAttribute{
				CustomType:    durationType{},
				Description:   "How long a lower replica count must be recommended before it applies. At most 1h. API default: 10m.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keep,
			},
			"scale_to_zero_window": schema.StringAttribute{
				CustomType: durationType{},
				Description: "How long the deployment must be idle before it scales to zero replicas. At least 5m. " +
					"Only applies when min_replica_count is 0. API default: 1h.",
				MarkdownDescription: "How long the deployment must be idle before it scales to zero replicas. At " +
					"least 5m. Only applies when `min_replica_count` is 0. API default: 1h.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keep,
			},
			"load_targets": schema.MapAttribute{
				Description: "Load targets that drive autoscaling. \"default\" is the target utilization for all " +
					"metrics, between 0.3 and 0.9; the API uses 0.8 when it is not set.",
				MarkdownDescription: "Load targets that drive autoscaling. `default` is the target utilization for " +
					"all metrics, between 0.3 and 0.9; the API uses 0.8 when it is not set.",
				ElementType: types.Float64Type,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"scaling_schedules": schema.MapNestedAttribute{
				Description: "Schedules that raise the minimum replica count for a period, keyed by name. At most " +
					"5. When several are active, the highest min_replica_count wins.",
				MarkdownDescription: "Schedules that raise the minimum replica count for a period, keyed by name. " +
					"At most 5. When several are active, the highest `min_replica_count` wins.",
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"min_replica_count": schema.Int64Attribute{
							Description: "Minimum replicas while the schedule is active.",
							Required:    true,
						},
						"schedule": schema.StringAttribute{
							Description: "When the schedule starts, as a 5-field cron expression, e.g. \"0 8 * * Mon-Fri\".",
							Required:    true,
						},
						"duration": schema.StringAttribute{
							CustomType:  durationType{},
							Description: "How long the schedule stays active each time it starts. Between 5m and 168h (7 days).",
							Required:    true,
						},
						"timezone": schema.StringAttribute{
							Description: "IANA time zone for the cron expression, e.g. \"America/New_York\" or \"UTC\".",
							Required:    true,
						},
						"description": schema.StringAttribute{
							Description: "What the schedule is for.",
							Optional:    true,
						},
						"disabled": schema.BoolAttribute{
							Description: "Turns the schedule off without removing it. Defaults to false.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
						},
					},
				},
			},
		},
	}
}

// autoscalingPolicyToAPI builds the request object. With full set, an absent
// schedule map is sent as empty, so an update that drops every schedule clears
// them whether the API merges or replaces the policy.
func autoscalingPolicyToAPI(ctx context.Context, obj types.Object, full bool) (*client.AutoscalingPolicy, diag.Diagnostics) {
	if obj.IsNull() || obj.IsUnknown() {
		return nil, nil
	}
	var m autoscalingPolicyModel
	diags := obj.As(ctx, &m, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, diags
	}

	out := &client.AutoscalingPolicy{}
	if m.ScaleUpWindow.set() {
		out.ScaleUpWindow = m.ScaleUpWindow.wire()
	}
	if m.ScaleDownWindow.set() {
		out.ScaleDownWindow = m.ScaleDownWindow.wire()
	}
	if m.ScaleToZeroWindow.set() {
		out.ScaleToZeroWindow = m.ScaleToZeroWindow.wire()
	}
	if !m.LoadTargets.IsNull() && !m.LoadTargets.IsUnknown() {
		diags.Append(m.LoadTargets.ElementsAs(ctx, &out.LoadTargets, false)...)
	}

	schedules := map[string]client.ScalingSchedule{}
	if !m.ScalingSchedules.IsNull() && !m.ScalingSchedules.IsUnknown() {
		var models map[string]scalingScheduleModel
		diags.Append(m.ScalingSchedules.ElementsAs(ctx, &models, false)...)
		for name, s := range models {
			schedules[name] = client.ScalingSchedule{
				MinReplicaCount: s.MinReplicaCount.ValueInt64(),
				Schedule:        s.Schedule.ValueString(),
				Duration:        s.Duration.wire(),
				Timezone:        s.Timezone.ValueString(),
				Description:     s.Description.ValueString(),
				Disabled:        s.Disabled.ValueBool(),
			}
		}
	}
	if len(schedules) > 0 || full {
		out.ScalingSchedules = &schedules
	}
	return out, diags
}

// autoscalingPolicyFromAPI converts the API's policy. prior is the planned or
// stored value, used to leave out what the API adds on its own: the "default"
// load target when the configuration set other targets only, and empty
// schedule descriptions.
func autoscalingPolicyFromAPI(ctx context.Context, api *client.AutoscalingPolicy, prior types.Object) (types.Object, diag.Diagnostics) {
	if api == nil {
		return types.ObjectNull(autoscalingPolicyAttrTypes), nil
	}
	var diags diag.Diagnostics

	var priorModel autoscalingPolicyModel
	havePrior := !prior.IsNull() && !prior.IsUnknown()
	if havePrior {
		diags.Append(prior.As(ctx, &priorModel, basetypes.ObjectAsOptions{})...)
	}

	m := autoscalingPolicyModel{
		ScaleUpWindow:     durationOrNull(api.ScaleUpWindow),
		ScaleDownWindow:   durationOrNull(api.ScaleDownWindow),
		ScaleToZeroWindow: durationOrNull(api.ScaleToZeroWindow),
	}

	targets := map[string]attr.Value{}
	for k, v := range api.LoadTargets {
		targets[k] = types.Float64Value(v)
	}
	if havePrior && !priorModel.LoadTargets.IsNull() && !priorModel.LoadTargets.IsUnknown() {
		if _, configured := priorModel.LoadTargets.Elements()[client.DefaultLoadTarget]; !configured {
			delete(targets, client.DefaultLoadTarget)
		}
	}
	m.LoadTargets = types.MapValueMust(types.Float64Type, targets)

	priorSchedules := map[string]scalingScheduleModel{}
	priorHasSchedules := havePrior && !priorModel.ScalingSchedules.IsNull() && !priorModel.ScalingSchedules.IsUnknown()
	if priorHasSchedules {
		diags.Append(priorModel.ScalingSchedules.ElementsAs(ctx, &priorSchedules, false)...)
	}
	var apiSchedules map[string]client.ScalingSchedule
	if api.ScalingSchedules != nil {
		apiSchedules = *api.ScalingSchedules
	}
	if len(apiSchedules) == 0 && !priorHasSchedules {
		m.ScalingSchedules = types.MapNull(scalingScheduleObjectType)
	} else {
		schedules := map[string]attr.Value{}
		for name, s := range apiSchedules {
			description := stringOrNull(s.Description)
			if p, ok := priorSchedules[name]; ok && !p.Description.IsNull() && !p.Description.IsUnknown() {
				description = types.StringValue(s.Description)
			}
			obj, d := types.ObjectValueFrom(ctx, scalingScheduleAttrTypes, scalingScheduleModel{
				MinReplicaCount: types.Int64Value(s.MinReplicaCount),
				Schedule:        types.StringValue(s.Schedule),
				Duration:        newDurationValue(s.Duration),
				Timezone:        types.StringValue(s.Timezone),
				Description:     description,
				Disabled:        types.BoolValue(s.Disabled),
			})
			diags.Append(d...)
			schedules[name] = obj
		}
		m.ScalingSchedules = types.MapValueMust(scalingScheduleObjectType, schedules)
	}

	obj, d := types.ObjectValueFrom(ctx, autoscalingPolicyAttrTypes, m)
	diags.Append(d...)
	return obj, diags
}

func durationOrNull(s string) durationValue {
	if s == "" {
		return newDurationNull()
	}
	return newDurationValue(s)
}

// validateAutoscalingPolicy applies the API's limits to the configured values.
// Unknown values (from variables or other resources) are skipped.
func validateAutoscalingPolicy(ctx context.Context, obj types.Object) diag.Diagnostics {
	var diags diag.Diagnostics
	if obj.IsNull() || obj.IsUnknown() {
		return diags
	}
	var m autoscalingPolicyModel
	diags.Append(obj.As(ctx, &m, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return diags
	}
	root := path.Root("autoscaling_policy")

	window := func(name string, v durationValue, minSecs, maxSecs int64) {
		if !v.set() {
			return
		}
		secs, err := v.seconds()
		switch {
		case err != nil:
			diags.AddAttributeError(root.AtName(name), "Invalid duration", err.Error())
		case secs < minSecs:
			diags.AddAttributeError(root.AtName(name), "Duration too short",
				fmt.Sprintf("%s must be at least %ds, got %q.", name, minSecs, v.ValueString()))
		case maxSecs > 0 && secs > maxSecs:
			diags.AddAttributeError(root.AtName(name), "Duration too long",
				fmt.Sprintf("%s must be at most %ds, got %q.", name, maxSecs, v.ValueString()))
		}
	}
	window("scale_up_window", m.ScaleUpWindow, 0, maxScaleWindowSeconds)
	window("scale_down_window", m.ScaleDownWindow, 0, maxScaleWindowSeconds)
	window("scale_to_zero_window", m.ScaleToZeroWindow, minScaleToZeroSeconds, 0)

	if !m.LoadTargets.IsNull() && !m.LoadTargets.IsUnknown() {
		if v, ok := m.LoadTargets.Elements()[client.DefaultLoadTarget].(types.Float64); ok && !v.IsNull() && !v.IsUnknown() {
			if f := v.ValueFloat64(); f < minDefaultLoadTarget || f > maxDefaultLoadTarget {
				diags.AddAttributeError(root.AtName("load_targets").AtMapKey(client.DefaultLoadTarget),
					"Invalid load target",
					fmt.Sprintf("The default load target must be between %g and %g, got %g.",
						minDefaultLoadTarget, maxDefaultLoadTarget, f))
			}
		}
	}

	if m.ScalingSchedules.IsNull() || m.ScalingSchedules.IsUnknown() {
		return diags
	}
	schedulesPath := root.AtName("scaling_schedules")
	if n := len(m.ScalingSchedules.Elements()); n > maxScalingSchedules {
		diags.AddAttributeError(schedulesPath, "Too many scaling schedules",
			fmt.Sprintf("A deployment can have at most %d scaling schedules, got %d.", maxScalingSchedules, n))
	}
	for name, v := range m.ScalingSchedules.Elements() {
		scheduleObj, ok := v.(types.Object)
		if !ok || scheduleObj.IsNull() || scheduleObj.IsUnknown() {
			continue
		}
		var s scalingScheduleModel
		diags.Append(scheduleObj.As(ctx, &s, basetypes.ObjectAsOptions{})...)
		if !s.Duration.set() {
			continue
		}
		p := schedulesPath.AtMapKey(name).AtName("duration")
		secs, err := s.Duration.seconds()
		switch {
		case err != nil:
			diags.AddAttributeError(p, "Invalid duration", err.Error())
		case secs < minScheduleDurationSeconds || secs > maxScheduleDurationSeconds:
			diags.AddAttributeError(p, "Invalid schedule duration",
				fmt.Sprintf("duration must be between %ds and %ds (7 days), got %q.",
					minScheduleDurationSeconds, maxScheduleDurationSeconds, s.Duration.ValueString()))
		}
	}
	return diags
}
