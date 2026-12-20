package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const deploymentRes = "fireworks_deployment.test"

// With no shape configured the provider asks for the default shape, and an
// unpinned placement (REGION_UNSPECIFIED) doesn't leak into state. Both used
// to fail against the real API.
func TestAccDeploymentResource_shape(t *testing.T) {
	mock := newMockFireworks(t)
	config := func(shapeLine string) string {
		return testProviderConfig(mock.URL) + fmt.Sprintf(`
resource "fireworks_deployment" "test" {
  base_model = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  %s
}`, shapeLine)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(deploymentRes, "deployment_shape", "default"),
					resource.TestCheckResourceAttr(deploymentRes, "deployment_shape_version", "accounts/fireworks/deploymentShapes/mock-default/versions/v1"),
					resource.TestCheckNoResourceAttr(deploymentRes, "region"),
					resource.TestCheckResourceAttr(deploymentRes, "accept_shapeless_risk", "false"),
				),
			},
			// Switching to a named shape updates in place.
			{
				Config: config(`deployment_shape = "accounts/fireworks/deploymentShapes/small"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(deploymentRes, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(deploymentRes, tfjsonpath.New("deployment_shape_version")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(deploymentRes, "deployment_shape", "accounts/fireworks/deploymentShapes/small"),
					resource.TestCheckResourceAttr(deploymentRes, "deployment_shape_version", "accounts/fireworks/deploymentShapes/small/versions/v1"),
				),
			},
			// A named shape survives import unchanged.
			{
				ResourceName:            deploymentRes,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"wait_for_ready"},
			},
			// "default" on an existing deployment keeps the current shape: the
			// update sends no shape and the version stays known in the plan.
			{
				Config: config(`deployment_shape = "default"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(deploymentRes, tfjsonpath.New("deployment_shape_version"),
							knownvalue.StringExact("accounts/fireworks/deploymentShapes/small/versions/v1")),
					},
				},
				Check: resource.TestCheckResourceAttr(deploymentRes, "deployment_shape_version", "accounts/fireworks/deploymentShapes/small/versions/v1"),
			},
			// Removing the attribute plans nothing.
			{
				Config:   config(""),
				PlanOnly: true,
			},
		},
	})
}

func TestAccDeploymentResource_region(t *testing.T) {
	mock := newMockFireworks(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testProviderConfig(mock.URL) + `
resource "fireworks_deployment" "test" {
  base_model = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  region     = "US_IOWA_1"
}`,
				Check: resource.TestCheckResourceAttr(deploymentRes, "region", "US_IOWA_1"),
			},
			// Dropping region from config keeps the deployment where it is.
			{
				Config: testProviderConfig(mock.URL) + `
resource "fireworks_deployment" "test" {
  base_model = "accounts/fireworks/models/llama-v3p1-8b-instruct"
}`,
				PlanOnly: true,
			},
		},
	})
}

func TestAccDeploymentResource_shapeless(t *testing.T) {
	mock := newMockFireworks(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// First, so the harness's final destroy runs with a valid config.
			{
				Config: testProviderConfig(mock.URL) + `
resource "fireworks_deployment" "test" {
  base_model            = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accept_shapeless_risk = true
  deployment_shape      = "default"
}`,
				ExpectError: regexp.MustCompile(`Conflicting deployment shape settings`),
			},
			// The real API requires accelerator_type when there's no shape.
			{
				Config: testProviderConfig(mock.URL) + `
resource "fireworks_deployment" "test" {
  base_model            = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accept_shapeless_risk = true
}`,
				ExpectError: regexp.MustCompile(`Missing accelerator_type`),
			},
			{
				Config: testProviderConfig(mock.URL) + `
resource "fireworks_deployment" "test" {
  base_model            = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type      = "NVIDIA_H100_80GB"
  accept_shapeless_risk = true
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(deploymentRes, "accept_shapeless_risk", "true"),
					resource.TestCheckNoResourceAttr(deploymentRes, "deployment_shape"),
					resource.TestCheckNoResourceAttr(deploymentRes, "deployment_shape_version"),
				),
			},
		},
	})
}
