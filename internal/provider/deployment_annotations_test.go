package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDeploymentResource_annotations(t *testing.T) {
	srv := newMockFireworks(t)
	mock, ok := srv.Config.Handler.(*mockFireworks)
	if !ok {
		t.Fatalf("unexpected mock handler type %T", srv.Config.Handler)
	}
	config := func(annotations string) string {
		return testProviderConfig(srv.URL) + fmt.Sprintf(`
resource "fireworks_deployment" "test" {
  base_model = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  %s
}

data "fireworks_deployment" "lookup" {
  id = fireworks_deployment.test.id
}`, annotations)
	}
	inPlace := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("fireworks_deployment.test", plancheck.ResourceActionUpdate),
		},
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Caught at plan time, before the API's 403. First, so the final
			// destroy runs with a valid config.
			{
				Config:      config(`annotations = { team = "ml" }`),
				ExpectError: regexp.MustCompile(`must start with "custom/"`),
			},
			// The mock adds a Fireworks-owned annotation; it must not appear in
			// state or as drift.
			{
				Config: config(`annotations = { "custom/team" = "ml" }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("fireworks_deployment.test", "annotations.%", "1"),
					resource.TestCheckResourceAttr("fireworks_deployment.test", "annotations.custom/team", "ml"),
					resource.TestCheckResourceAttr("data.fireworks_deployment.lookup", "annotations.custom/team", "ml"),
					mockAnnotationsAre(mock, map[string]string{"custom/team": "ml", mockSystemAnnotation: "mock"}),
				),
			},
			{
				Config:           config(`annotations = { "custom/team" = "ml", "custom/env" = "prod" }`),
				ConfigPlanChecks: inPlace,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("fireworks_deployment.test", "annotations.%", "2"),
					resource.TestCheckResourceAttr("fireworks_deployment.test", "annotations.custom/env", "prod"),
				),
			},
			{
				ResourceName:            "fireworks_deployment.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"wait_for_ready", "deployment_shape"},
			},
			// Removing them clears the custom ones and keeps the system one.
			{
				Config:           config(``),
				ConfigPlanChecks: inPlace,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("fireworks_deployment.test", "annotations.%"),
					mockAnnotationsAre(mock, map[string]string{mockSystemAnnotation: "mock"}),
				),
			},
		},
	})
}

func mockAnnotationsAre(m *mockFireworks, want map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["fireworks_deployment.test"]
		if !ok {
			return fmt.Errorf("deployment not in state")
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		dep, ok := m.deployments[rs.Primary.ID]
		if !ok {
			return fmt.Errorf("deployment %s not in mock", rs.Primary.ID)
		}
		got := map[string]string{}
		if dep.Annotations != nil {
			got = *dep.Annotations
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			return fmt.Errorf("mock annotations = %v, want %v", got, want)
		}
		return nil
	}
}
