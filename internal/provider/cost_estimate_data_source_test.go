package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const costDS = "data.fireworks_cost_estimate.test"

func costConfig(url, body string) string {
	return testProviderConfig(url) + fmt.Sprintf(`
data "fireworks_cost_estimate" "test" {
  %s
}`, body)
}

func TestAccCostEstimateDataSource(t *testing.T) {
	mock := newMockFireworks(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Defaults: 1 GPU, 0 to 1 replicas, 730 hours.
			{
				Config: costConfig(mock.URL, `accelerator_type = "NVIDIA_H100_80GB"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(costDS, "gpu_hourly_rate_usd", "8"),
					resource.TestCheckResourceAttr(costDS, "rate_source", "Fireworks published on-demand rate as of "+gpuRatesAsOf),
					resource.TestCheckResourceAttr(costDS, "accelerator_count", "1"),
					resource.TestCheckResourceAttr(costDS, "min_replica_count", "0"),
					resource.TestCheckResourceAttr(costDS, "max_replica_count", "1"),
					resource.TestCheckResourceAttr(costDS, "hours_per_month", "730"),
					resource.TestCheckResourceAttr(costDS, "replica_hourly_usd", "8"),
					resource.TestCheckResourceAttr(costDS, "min_hourly_usd", "0"),
					resource.TestCheckResourceAttr(costDS, "max_hourly_usd", "8"),
					resource.TestCheckResourceAttr(costDS, "min_monthly_usd", "0"),
					resource.TestCheckResourceAttr(costDS, "max_monthly_usd", "5840"),
				),
			},
			// 2 GPUs per replica, 1 to 4 replicas: 2 x 13 = 26/h per replica.
			{
				Config: costConfig(mock.URL, `accelerator_type  = "NVIDIA_B200_180GB"
  accelerator_count = 2
  min_replica_count = 1
  max_replica_count = 4`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(costDS, "replica_hourly_usd", "26"),
					resource.TestCheckResourceAttr(costDS, "min_hourly_usd", "26"),
					resource.TestCheckResourceAttr(costDS, "max_hourly_usd", "104"),
					resource.TestCheckResourceAttr(costDS, "min_monthly_usd", "18980"),
					resource.TestCheckResourceAttr(costDS, "max_monthly_usd", "75920"),
				),
			},
			// Preemptible halves the rate; region-restricted multiplies by 1.5.
			{
				Config: costConfig(mock.URL, `accelerator_type  = "NVIDIA_H100_80GB"
  preemptible       = true
  region_restricted = true`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(costDS, "gpu_hourly_rate_usd", "8"),
					resource.TestCheckResourceAttr(costDS, "effective_gpu_hourly_rate_usd", "6"),
					resource.TestCheckResourceAttr(costDS, "max_monthly_usd", "4380"),
				),
			},
			// An unlisted GPU works with a rate from the configuration.
			{
				Config: costConfig(mock.URL, `accelerator_type    = "NVIDIA_A100_80GB"
  gpu_hourly_rate_usd = 2.9
  max_replica_count   = 3
  hours_per_month     = 100`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(costDS, "rate_source", "gpu_hourly_rate_usd in the configuration"),
					resource.TestCheckResourceAttr(costDS, "max_hourly_usd", "8.7"),
					resource.TestCheckResourceAttr(costDS, "max_monthly_usd", "870"),
				),
			},
			// min above the default max raises the max with it.
			{
				Config: costConfig(mock.URL, `accelerator_type  = "NVIDIA_H200_141GB"
  min_replica_count = 2`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(costDS, "max_replica_count", "2"),
					resource.TestCheckResourceAttr(costDS, "min_hourly_usd", "16"),
					resource.TestCheckResourceAttr(costDS, "max_hourly_usd", "16"),
				),
			},
		},
	})
}

func TestAccCostEstimateDataSource_validation(t *testing.T) {
	mock := newMockFireworks(t)
	cases := []struct{ body, want string }{
		{`accelerator_type = "NVIDIA_A100_80GB"`, `No built-in rate for this GPU`},
		{`accelerator_type = "NVIDIA_H100_80GB"` + "\n  accelerator_count = 0", `accelerator_count must be at least 1`},
		{`accelerator_type = "NVIDIA_H100_80GB"` + "\n  min_replica_count = -1", `can't be negative`},
		{`accelerator_type = "NVIDIA_H100_80GB"` + "\n  min_replica_count = 3\n  max_replica_count = 2", `can't be less than min_replica_count`},
		{`accelerator_type = "NVIDIA_H100_80GB"` + "\n  gpu_hourly_rate_usd = 0", `gpu_hourly_rate_usd must be more than 0`},
		{`accelerator_type = "NVIDIA_H100_80GB"` + "\n  hours_per_month = 800", `hours_per_month must be more than 0`},
	}
	steps := make([]resource.TestStep, 0, len(cases))
	for _, c := range cases {
		steps = append(steps, resource.TestStep{
			Config:      costConfig(mock.URL, c.body),
			ExpectError: regexp.MustCompile(c.want),
		})
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}

// Every built-in rate must be a positive price for a real accelerator name.
func TestGPURateTable(t *testing.T) {
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(gpuRatesAsOf) {
		t.Errorf("gpuRatesAsOf %q is not a YYYY-MM-DD date", gpuRatesAsOf)
	}
	for gpu, rate := range gpuHourlyRatesUSD {
		if rate <= 0 {
			t.Errorf("%s has a non-positive rate %g", gpu, rate)
		}
		if !regexp.MustCompile(`^(NVIDIA|AMD)_[A-Z0-9_]+$`).MatchString(gpu) {
			t.Errorf("%q doesn't look like an accelerator type", gpu)
		}
	}
}

// The budget-guardrail use case: the plan fails when the worst case is over
// budget, and applies when it fits.
func TestAccUseCase_budgetGuardrail(t *testing.T) {
	mock := newMockFireworks(t)
	const dep = "fireworks_deployment.llama"
	budget := func(usd int) config.Variables {
		return config.Variables{"monthly_budget_usd": config.IntegerVariable(usd)}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// 1x H100 at $8/h, up to 2 replicas, 730 h: $11,680 worst case.
			{
				Config:          useCaseConfig(t, mock.URL, "budget-guardrail"),
				ConfigVariables: budget(5000),
				ExpectError:     regexp.MustCompile(`(?s)11680.*over the monthly budget of USD 5000`),
			},
			{
				Config:          useCaseConfig(t, mock.URL, "budget-guardrail"),
				ConfigVariables: budget(12000),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dep, "max_replica_count", "2"),
					resource.TestCheckResourceAttr(dep, "autoscaling_policy.scale_to_zero_window", "10m"),
					resource.TestCheckOutput("worst_case_monthly_usd", "11680"),
					resource.TestCheckOutput("idle_monthly_usd", "0"),
				),
			},
		},
	})
}
