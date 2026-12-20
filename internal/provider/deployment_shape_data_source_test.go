package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const shapeDS = "data.fireworks_deployment_shape.test"

func shapeConfig(url, body string) string {
	return testProviderConfig(url) + fmt.Sprintf(`
data "fireworks_deployment_shape" "test" {
  %s
}`, body)
}

func TestAccDeploymentShapeDataSource_match(t *testing.T) {
	mock := newMockFireworks(t)
	const llama = `base_model = "accounts/fireworks/models/llama-v3p1-8b-instruct"`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// No filters: the first match, which is what "default" picks.
			{
				Config: shapeConfig(mock.URL, llama),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(shapeDS, "version", "accounts/fireworks/deploymentShapes/llama-v3p1-8b-instruct-throughput/versions/tzb1g9ok"),
					resource.TestCheckResourceAttr(shapeDS, "id", "accounts/fireworks/deploymentShapes/llama-v3p1-8b-instruct-throughput/versions/tzb1g9ok"),
					resource.TestCheckResourceAttr(shapeDS, "name", "accounts/fireworks/deploymentShapes/llama-v3p1-8b-instruct-throughput"),
					resource.TestCheckResourceAttr(shapeDS, "preset_type", "THROUGHPUT"),
					resource.TestCheckResourceAttr(shapeDS, "accelerator_type", "NVIDIA_H100_80GB"),
					resource.TestCheckResourceAttr(shapeDS, "accelerator_count", "1"),
					resource.TestCheckResourceAttr(shapeDS, "precision", "FP8"),
					resource.TestCheckResourceAttr(shapeDS, "multi_lora", "false"),
					resource.TestCheckResourceAttr(shapeDS, "capabilities.#", "0"),
				),
			},
			// preset_type picks a different shape; case doesn't matter.
			{
				Config: shapeConfig(mock.URL, llama+"\n  preset_type = \"minimal\""),
				Check:  resource.TestCheckResourceAttr(shapeDS, "version", "accounts/fireworks/deploymentShapes/llama-v3p1-8b-instruct-minimal/versions/reyc3cot"),
			},
			// accelerator_type is filtered client-side; the API ignores it.
			{
				Config:      shapeConfig(mock.URL, llama+"\n  accelerator_type = \"NVIDIA_H200_141GB\""),
				ExpectError: regexp.MustCompile(`(?s)none of the validated shapes.*llama-v3p1-8b-instruct-fast`),
			},
			{
				Config:      shapeConfig(mock.URL, llama+"\n  enable_addons = true"),
				ExpectError: regexp.MustCompile(`supports LoRA addons`),
			},
		},
	})
}

func TestAccDeploymentShapeDataSource_multiLoRA(t *testing.T) {
	mock := newMockFireworks(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: shapeConfig(mock.URL, `base_model    = "accounts/fireworks/models/mistral-7b"
  enable_addons = true`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(shapeDS, "name", "accounts/fireworks/deploymentShapes/un5mmc48"),
					resource.TestCheckResourceAttr(shapeDS, "multi_lora", "true"),
					resource.TestCheckResourceAttr(shapeDS, "capabilities.0", "MULTI_LORA"),
					resource.TestCheckResourceAttr(shapeDS, "precision", "FP16"),
				),
			},
		},
	})
}

func TestAccDeploymentShapeDataSource_byName(t *testing.T) {
	mock := newMockFireworks(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: shapeConfig(mock.URL, `name = "accounts/fireworks/deploymentShapes/llama-v3p1-8b-instruct-fast"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(shapeDS, "version", "accounts/fireworks/deploymentShapes/llama-v3p1-8b-instruct-fast/versions/no16sh0m"),
					resource.TestCheckResourceAttr(shapeDS, "base_model", "accounts/fireworks/models/llama-v3p1-8b-instruct"),
					resource.TestCheckResourceAttr(shapeDS, "preset_type", "FAST"),
					resource.TestCheckResourceAttr(shapeDS, "display_name", "Llama 3.1 8B Instruct FP8 1x H100 Fast"),
				),
			},
			{
				Config:      shapeConfig(mock.URL, `name = "accounts/fireworks/deploymentShapes/no-such-shape"`),
				ExpectError: regexp.MustCompile(`Error reading deployment shape`),
			},
		},
	})
}

func TestAccDeploymentShapeDataSource_validation(t *testing.T) {
	mock := newMockFireworks(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      shapeConfig(mock.URL, ``),
				ExpectError: regexp.MustCompile(`Exactly one of name or base_model`),
			},
			{
				Config: shapeConfig(mock.URL, `name       = "accounts/fireworks/deploymentShapes/un5mmc48"
  base_model = "accounts/fireworks/models/mistral-7b"`),
				ExpectError: regexp.MustCompile(`Exactly one of name or base_model`),
			},
			{
				Config: shapeConfig(mock.URL, `name        = "accounts/fireworks/deploymentShapes/un5mmc48"
  preset_type = "FAST"`),
				ExpectError: regexp.MustCompile(`Filter used with name`),
			},
			{
				Config:      shapeConfig(mock.URL, `base_model = "accounts/fireworks/models/does-not-exist"`),
				ExpectError: regexp.MustCompile(`not found`),
			},
		},
	})
}

// The data source feeds straight into a deployment.
func TestAccDeploymentShapeDataSource_withDeployment(t *testing.T) {
	mock := newMockFireworks(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testProviderConfig(mock.URL) + `
data "fireworks_deployment_shape" "minimal" {
  base_model  = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  preset_type = "MINIMAL"
}

resource "fireworks_deployment" "test" {
  base_model       = data.fireworks_deployment_shape.minimal.base_model
  deployment_shape = data.fireworks_deployment_shape.minimal.version
}`,
				Check: resource.TestCheckResourceAttr("fireworks_deployment.test", "deployment_shape_version",
					"accounts/fireworks/deploymentShapes/llama-v3p1-8b-instruct-minimal/versions/reyc3cot"),
			},
		},
	})
}
