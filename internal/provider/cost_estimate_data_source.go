package provider

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// gpuHourlyRatesUSD holds Fireworks' published on-demand rates in USD per
// GPU-hour, read from https://fireworks.ai/pricing on gpuRatesAsOf. The API
// has no price data, so this table has to be updated by hand; the
// gpu_hourly_rate_usd argument overrides it. GPUs the pricing page doesn't
// list (A100, A10G, L4, AMD) have no entry.
var gpuHourlyRatesUSD = map[string]float64{
	"NVIDIA_H100_80GB":  8.00,
	"NVIDIA_H200_141GB": 8.00,
	"NVIDIA_B200_180GB": 13.00,
	"NVIDIA_B300_288GB": 15.00,
	"NVIDIA_GB300":      20.00,
}

const (
	gpuRatesAsOf = "2026-12-21"

	// Published adjustments: region-restricted deployments cost 1.5x, and
	// preemptible deployments are billed at 50% off.
	regionRestrictedMultiplier = 1.5
	preemptibleMultiplier      = 0.5

	// 365 days / 12 months * 24 hours.
	defaultHoursPerMonth = 730.0
	maxHoursPerMonth     = 744.0
)

var _ datasource.DataSource = &CostEstimateDataSource{}

func NewCostEstimateDataSource() datasource.DataSource {
	return &CostEstimateDataSource{}
}

// CostEstimateDataSource works out what a deployment costs per hour and per
// month, at its minimum and maximum replica counts. It makes no API calls, so
// the numbers are known at plan time and can be used in preconditions.
type CostEstimateDataSource struct{}

type CostEstimateDataSourceModel struct {
	AcceleratorType  types.String  `tfsdk:"accelerator_type"`
	AcceleratorCount types.Int64   `tfsdk:"accelerator_count"`
	MinReplicaCount  types.Int64   `tfsdk:"min_replica_count"`
	MaxReplicaCount  types.Int64   `tfsdk:"max_replica_count"`
	GPUHourlyRate    types.Float64 `tfsdk:"gpu_hourly_rate_usd"`
	Preemptible      types.Bool    `tfsdk:"preemptible"`
	RegionRestricted types.Bool    `tfsdk:"region_restricted"`
	HoursPerMonth    types.Float64 `tfsdk:"hours_per_month"`

	RateSource       types.String  `tfsdk:"rate_source"`
	EffectiveGPURate types.Float64 `tfsdk:"effective_gpu_hourly_rate_usd"`
	ReplicaHourly    types.Float64 `tfsdk:"replica_hourly_usd"`
	MinHourly        types.Float64 `tfsdk:"min_hourly_usd"`
	MaxHourly        types.Float64 `tfsdk:"max_hourly_usd"`
	MinMonthly       types.Float64 `tfsdk:"min_monthly_usd"`
	MaxMonthly       types.Float64 `tfsdk:"max_monthly_usd"`
}

func (d *CostEstimateDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cost_estimate"
}

func (d *CostEstimateDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	known := strings.Join(knownGPUs(), ", ")

	resp.Schema = schema.Schema{
		Description: "Estimates what an on-demand deployment costs per hour and per month at its minimum and " +
			"maximum replica counts. It makes no API calls, so the result is known at plan time and can be used in " +
			"a precondition to stop a plan that could exceed a budget. Fireworks bills per GPU-second while " +
			"replicas are up, and nothing while scaled to zero, so real cost falls between the minimum and the " +
			"maximum. The built-in rates are Fireworks' published on-demand prices as of " + gpuRatesAsOf + "; they " +
			"can be out of date, and gpu_hourly_rate_usd overrides them.",
		MarkdownDescription: "Estimates what an on-demand deployment costs per hour and per month at its minimum " +
			"and maximum replica counts. It makes no API calls, so the result is known at plan time and can be " +
			"used in a `precondition` to stop a plan that could exceed a budget.\n\n" +
			"Fireworks bills per GPU-second while replicas are up, and nothing while scaled to zero, so real cost " +
			"falls between the minimum and the maximum.\n\n" +
			"~> The built-in rates are Fireworks' [published on-demand prices](https://fireworks.ai/pricing) as of " +
			gpuRatesAsOf + ". They can be out of date, and they don't include reserved-capacity pricing. Set " +
			"`gpu_hourly_rate_usd` to use your own rate.",
		Attributes: map[string]schema.Attribute{
			"accelerator_type": schema.StringAttribute{
				Description: "GPU type, e.g. NVIDIA_H100_80GB. Built-in rates exist for: " + known + ".",
				Required:    true,
			},
			"accelerator_count": schema.Int64Attribute{
				Description: "GPUs per replica. Defaults to 1.",
				Optional:    true,
				Computed:    true,
			},
			"min_replica_count": schema.Int64Attribute{
				Description: "Minimum replicas. Defaults to 0.",
				Optional:    true,
				Computed:    true,
			},
			"max_replica_count": schema.Int64Attribute{
				Description: "Maximum replicas. Defaults to the larger of min_replica_count and 1.",
				Optional:    true,
				Computed:    true,
			},
			"gpu_hourly_rate_usd": schema.Float64Attribute{
				Description: "On-demand price of one GPU for one hour, in USD, before the preemptible and region " +
					"adjustments. Defaults to the built-in rate for accelerator_type; required for GPU types " +
					"without one.",
				Optional: true,
				Computed: true,
			},
			"preemptible": schema.BoolAttribute{
				Description: "Estimate a preemptible deployment, billed at 50% off. Defaults to false.",
				Optional:    true,
			},
			"region_restricted": schema.BoolAttribute{
				Description: "Estimate a region-restricted deployment, priced at 1.5x. Defaults to false.",
				Optional:    true,
			},
			"hours_per_month": schema.Float64Attribute{
				Description: "Hours in the month used for the monthly figures. Defaults to 730.",
				Optional:    true,
				Computed:    true,
			},
			"rate_source": schema.StringAttribute{
				Description: "Where the GPU rate came from: the built-in price list and its date, or the configuration.",
				Computed:    true,
			},
			"effective_gpu_hourly_rate_usd": schema.Float64Attribute{
				Description: "GPU rate after the preemptible and region adjustments.",
				Computed:    true,
			},
			"replica_hourly_usd": schema.Float64Attribute{
				Description: "Cost of one replica for one hour.",
				Computed:    true,
			},
			"min_hourly_usd": schema.Float64Attribute{
				Description: "Hourly cost with min_replica_count replicas up.",
				Computed:    true,
			},
			"max_hourly_usd": schema.Float64Attribute{
				Description: "Hourly cost with max_replica_count replicas up.",
				Computed:    true,
			},
			"min_monthly_usd": schema.Float64Attribute{
				Description: "Monthly cost with min_replica_count replicas up the whole month.",
				Computed:    true,
			},
			"max_monthly_usd": schema.Float64Attribute{
				Description: "Monthly cost with max_replica_count replicas up the whole month: the worst case.",
				Computed:    true,
			},
		},
	}
}

func (d *CostEstimateDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data CostEstimateDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	gpu := data.AcceleratorType.ValueString()

	count := int64(1)
	if !data.AcceleratorCount.IsNull() {
		count = data.AcceleratorCount.ValueInt64()
	}
	if count < 1 {
		resp.Diagnostics.AddAttributeError(path.Root("accelerator_count"), "Invalid accelerator count",
			fmt.Sprintf("accelerator_count must be at least 1, got %d.", count))
	}

	minReplicas := data.MinReplicaCount.ValueInt64() // null is 0
	maxReplicas := max(minReplicas, 1)
	if !data.MaxReplicaCount.IsNull() {
		maxReplicas = data.MaxReplicaCount.ValueInt64()
	}
	if minReplicas < 0 {
		resp.Diagnostics.AddAttributeError(path.Root("min_replica_count"), "Invalid replica count",
			fmt.Sprintf("min_replica_count can't be negative, got %d.", minReplicas))
	}
	if maxReplicas < minReplicas {
		resp.Diagnostics.AddAttributeError(path.Root("max_replica_count"), "Invalid replica count",
			fmt.Sprintf("max_replica_count (%d) can't be less than min_replica_count (%d).", maxReplicas, minReplicas))
	}

	hours := defaultHoursPerMonth
	if !data.HoursPerMonth.IsNull() {
		hours = data.HoursPerMonth.ValueFloat64()
	}
	if hours <= 0 || hours > maxHoursPerMonth {
		resp.Diagnostics.AddAttributeError(path.Root("hours_per_month"), "Invalid hours per month",
			fmt.Sprintf("hours_per_month must be more than 0 and at most %g, got %g.", maxHoursPerMonth, hours))
	}

	var rate float64
	var source string
	if !data.GPUHourlyRate.IsNull() {
		rate = data.GPUHourlyRate.ValueFloat64()
		source = "gpu_hourly_rate_usd in the configuration"
		if rate <= 0 {
			resp.Diagnostics.AddAttributeError(path.Root("gpu_hourly_rate_usd"), "Invalid GPU rate",
				fmt.Sprintf("gpu_hourly_rate_usd must be more than 0, got %g.", rate))
		}
	} else {
		builtIn, ok := gpuHourlyRatesUSD[gpu]
		if !ok {
			resp.Diagnostics.AddAttributeError(path.Root("accelerator_type"), "No built-in rate for this GPU",
				fmt.Sprintf("Fireworks' pricing page listed no on-demand rate for %q as of %s. Set gpu_hourly_rate_usd, "+
					"or use one of: %s.", gpu, gpuRatesAsOf, strings.Join(knownGPUs(), ", ")))
		}
		rate = builtIn
		source = fmt.Sprintf("Fireworks published on-demand rate as of %s", gpuRatesAsOf)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	effective := rate
	if data.Preemptible.ValueBool() {
		effective *= preemptibleMultiplier
	}
	if data.RegionRestricted.ValueBool() {
		effective *= regionRestrictedMultiplier
	}
	replicaHourly := effective * float64(count)

	data.AcceleratorCount = types.Int64Value(count)
	data.MinReplicaCount = types.Int64Value(minReplicas)
	data.MaxReplicaCount = types.Int64Value(maxReplicas)
	data.GPUHourlyRate = types.Float64Value(rate)
	data.HoursPerMonth = types.Float64Value(hours)
	data.RateSource = types.StringValue(source)
	data.EffectiveGPURate = types.Float64Value(roundTo(effective, 4))
	data.ReplicaHourly = types.Float64Value(roundTo(replicaHourly, 4))
	data.MinHourly = types.Float64Value(roundTo(replicaHourly*float64(minReplicas), 4))
	data.MaxHourly = types.Float64Value(roundTo(replicaHourly*float64(maxReplicas), 4))
	data.MinMonthly = types.Float64Value(roundTo(replicaHourly*float64(minReplicas)*hours, 2))
	data.MaxMonthly = types.Float64Value(roundTo(replicaHourly*float64(maxReplicas)*hours, 2))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func knownGPUs() []string {
	names := make([]string, 0, len(gpuHourlyRatesUSD))
	for name := range gpuHourlyRatesUSD {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func roundTo(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
