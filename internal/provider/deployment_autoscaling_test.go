package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func autoscalingConfig(url, policy string) string {
	return testProviderConfig(url) + fmt.Sprintf(`
resource "fireworks_deployment" "test" {
  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  min_replica_count = 0
  max_replica_count = 3
  %s
}`, policy)
}

// mockPolicy returns the policy the mock holds for the deployment in state.
func mockPolicy(m *mockFireworks, s *terraform.State) (*client.AutoscalingPolicy, error) {
	rs, ok := s.RootModule().Resources[deploymentRes]
	if !ok {
		return nil, fmt.Errorf("deployment not in state")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	dep, ok := m.deployments[rs.Primary.ID]
	if !ok || dep.AutoscalingPolicy == nil {
		return nil, fmt.Errorf("deployment %s has no policy in mock", rs.Primary.ID)
	}
	return dep.AutoscalingPolicy, nil
}

// The docs don't say whether an update replaces the autoscaling policy or
// merges into it, so the same steps run against a mock doing each.
func TestAccDeploymentResource_autoscalingPolicy(t *testing.T) {
	for name, merge := range map[string]bool{"replace": false, "merge": true} {
		t.Run(name, func(t *testing.T) { testAutoscalingPolicy(t, merge) })
	}
}

func testAutoscalingPolicy(t *testing.T, merge bool) {
	srv := newMockFireworks(t)
	mock, ok := srv.Config.Handler.(*mockFireworks)
	if !ok {
		t.Fatalf("unexpected mock handler type %T", srv.Config.Handler)
	}
	mock.mu.Lock()
	mock.mergeAutoscaling = merge
	mock.mu.Unlock()
	const policy = "autoscaling_policy."
	inPlace := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(deploymentRes, plancheck.ResourceActionUpdate),
		},
	}
	tenMinutes := `autoscaling_policy = {
    scale_to_zero_window = "10m"
  }`
	withSchedule := `autoscaling_policy = {
    scale_to_zero_window = "10m"
    scale_down_window    = "5m"
    scaling_schedules = {
      business-hours = {
        min_replica_count = 1
        schedule          = "0 8 * * Mon-Fri"
        duration          = "10h"
        timezone          = "America/New_York"
      }
    }
  }`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// With no block, the API's defaults are read back.
			{
				Config: autoscalingConfig(srv.URL, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(deploymentRes, policy+"scale_up_window", "30s"),
					resource.TestCheckResourceAttr(deploymentRes, policy+"scale_down_window", "600s"),
					resource.TestCheckResourceAttr(deploymentRes, policy+"scale_to_zero_window", "3600s"),
					resource.TestCheckResourceAttr(deploymentRes, policy+"load_targets.default", "0.8"),
					resource.TestCheckNoResourceAttr(deploymentRes, policy+"scaling_schedules.%"),
				),
			},
			// "10m" is sent as "600s" and kept as written; unset fields keep
			// their values.
			{
				Config:           autoscalingConfig(srv.URL, tenMinutes),
				ConfigPlanChecks: inPlace,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(deploymentRes, policy+"scale_to_zero_window", "10m"),
					resource.TestCheckResourceAttr(deploymentRes, policy+"scale_down_window", "600s"),
					func(s *terraform.State) error {
						p, err := mockPolicy(mock, s)
						if err != nil {
							return err
						}
						if p.ScaleToZeroWindow != "600s" || p.ScaleDownWindow != "600s" || p.ScaleUpWindow != "30s" {
							return fmt.Errorf("mock policy = %+v", *p)
						}
						return nil
					},
				),
			},
			// The API reports "600s"; that is not drift from "10m".
			{
				Config:   autoscalingConfig(srv.URL, tenMinutes),
				PlanOnly: true,
			},
			{
				Config:           autoscalingConfig(srv.URL, withSchedule),
				ConfigPlanChecks: inPlace,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(deploymentRes, policy+"scale_down_window", "5m"),
					resource.TestCheckResourceAttr(deploymentRes, policy+"scaling_schedules.%", "1"),
					resource.TestCheckResourceAttr(deploymentRes, policy+"scaling_schedules.business-hours.duration", "10h"),
					resource.TestCheckResourceAttr(deploymentRes, policy+"scaling_schedules.business-hours.disabled", "false"),
					resource.TestCheckNoResourceAttr(deploymentRes, policy+"scaling_schedules.business-hours.description"),
					func(s *terraform.State) error {
						p, err := mockPolicy(mock, s)
						if err != nil {
							return err
						}
						sched, ok := (*p.ScalingSchedules)["business-hours"]
						if !ok || sched.Duration != "36000s" || sched.MinReplicaCount != 1 || p.ScaleDownWindow != "300s" {
							return fmt.Errorf("mock policy = %+v, schedules = %+v", *p, *p.ScalingSchedules)
						}
						return nil
					},
				),
			},
			{
				Config:   autoscalingConfig(srv.URL, withSchedule),
				PlanOnly: true,
			},
			// Dropping the schedule clears it on the API and keeps the windows.
			{
				Config:           autoscalingConfig(srv.URL, tenMinutes),
				ConfigPlanChecks: inPlace,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(deploymentRes, policy+"scaling_schedules.%"),
					// No longer configured, so the stored value is kept as written.
					resource.TestCheckResourceAttr(deploymentRes, policy+"scale_down_window", "5m"),
					func(s *terraform.State) error {
						p, err := mockPolicy(mock, s)
						if err != nil {
							return err
						}
						if len(*p.ScalingSchedules) != 0 || p.ScaleToZeroWindow != "600s" || p.ScaleDownWindow != "300s" {
							return fmt.Errorf("mock policy = %+v, schedules = %+v", *p, *p.ScalingSchedules)
						}
						return nil
					},
				),
			},
			// Removing the block keeps the current settings.
			{
				Config:   autoscalingConfig(srv.URL, ""),
				PlanOnly: true,
			},
		},
	})
}

// The API adds a "default" load target when only other targets are set. It
// must not show up as a change.
func TestAccDeploymentResource_loadTargets(t *testing.T) {
	srv := newMockFireworks(t)
	rps := `autoscaling_policy = {
    load_targets = {
      requests_per_second = 5
    }
  }`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: autoscalingConfig(srv.URL, rps),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(deploymentRes, "autoscaling_policy.load_targets.%", "1"),
					resource.TestCheckResourceAttr(deploymentRes, "autoscaling_policy.load_targets.requests_per_second", "5"),
				),
			},
			{
				Config:   autoscalingConfig(srv.URL, rps),
				PlanOnly: true,
			},
			{
				Config: autoscalingConfig(srv.URL, `autoscaling_policy = {
    load_targets = {
      default = 0.5
    }
  }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(deploymentRes, "autoscaling_policy.load_targets.%", "1"),
					resource.TestCheckResourceAttr(deploymentRes, "autoscaling_policy.load_targets.default", "0.5"),
				),
			},
			// Import reads the policy back in the API's own spelling.
			{
				ResourceName:            deploymentRes,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"wait_for_ready", "deployment_shape"},
			},
		},
	})
}

// Limits are checked at plan time, before anything is sent to the API.
func TestAccDeploymentResource_autoscalingValidation(t *testing.T) {
	srv := newMockFireworks(t)
	schedule := func(duration string) string {
		return fmt.Sprintf(`autoscaling_policy = {
    scaling_schedules = {
      nightly = {
        min_replica_count = 1
        schedule          = "0 1 * * *"
        duration          = %q
        timezone          = "UTC"
      }
    }
  }`, duration)
	}
	six := "autoscaling_policy = {\n    scaling_schedules = {\n"
	for i := 0; i < 6; i++ {
		six += fmt.Sprintf("      s%d = { min_replica_count = 1, schedule = \"0 %d * * *\", duration = \"1h\", timezone = \"UTC\" }\n", i, i)
	}
	six += "    }\n  }"

	cases := []struct {
		policy string
		want   string
	}{
		{`autoscaling_policy = { scale_to_zero_window = "1m" }`, `scale_to_zero_window must be at least 300s`},
		{`autoscaling_policy = { scale_up_window = "2h" }`, `scale_up_window must be at most 3600s`},
		{`autoscaling_policy = { scale_down_window = "soon" }`, `is not a duration`},
		{`autoscaling_policy = { scale_down_window = "1500ms" }`, `whole, non-negative number of seconds`},
		{`autoscaling_policy = { load_targets = { default = 1.5 } }`, `must be between 0.3 and 0.9`},
		{schedule("1m"), `duration must be between 300s and 604800s`},
		{schedule("200h"), `duration must be between 300s and 604800s`},
		{six, `at most 5 scaling schedules`},
	}
	steps := make([]resource.TestStep, 0, len(cases))
	for _, c := range cases {
		steps = append(steps, resource.TestStep{
			Config:      autoscalingConfig(srv.URL, c.policy),
			ExpectError: regexp.MustCompile(c.want),
		})
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}
