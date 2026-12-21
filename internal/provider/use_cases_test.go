package provider

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

// useCaseConfig loads examples/use-cases/<name>/main.tf and points it at the
// mock: the terraform block and the empty provider block are swapped for the
// test provider config. Everything else runs exactly as published.
func useCaseConfig(t *testing.T, mockURL, name string) string {
	t.Helper()
	raw, err := os.ReadFile("../../examples/use-cases/" + name + "/main.tf")
	if err != nil {
		t.Fatalf("reading use case %s: %v", name, err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	src = stripBlock(t, src, "terraform {")
	if !strings.Contains(src, `provider "fireworks" {}`) {
		t.Fatalf("use case %s has no empty provider block to replace", name)
	}
	src = strings.Replace(src, `provider "fireworks" {}`, "", 1)
	return testProviderConfig(mockURL) + src
}

// stripBlock removes the first top-level block that starts with header.
func stripBlock(t *testing.T, src, header string) string {
	t.Helper()
	start := strings.Index(src, header)
	if start < 0 {
		t.Fatalf("no %q block found", header)
	}
	depth := 0
	for i := start; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[:start] + src[i+1:]
			}
		}
	}
	t.Fatalf("unterminated %q block", header)
	return ""
}

func TestAccUseCase_serveModel(t *testing.T) {
	mock := newMockFireworks(t)
	const dep = "fireworks_deployment.llama"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:          useCaseConfig(t, mock.URL, "serve-model"),
				ConfigVariables: config.Variables{"environment": config.StringVariable("prod")},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dep, "deployment_shape_version",
						"accounts/fireworks/deploymentShapes/llama-v3p1-8b-instruct-minimal/versions/reyc3cot"),
					resource.TestCheckResourceAttr(dep, "min_replica_count", "0"),
					resource.TestCheckResourceAttr(dep, "max_replica_count", "4"),
					resource.TestCheckResourceAttr(dep, "display_name", "llama-prod"),
					resource.TestCheckResourceAttr(dep, "annotations.custom/env", "prod"),
					resource.TestCheckResourceAttr(dep, "annotations.custom/team", "ml-platform"),
					resource.TestMatchOutput("model", regexp.MustCompile(
						`^accounts/fireworks/models/llama-v3p1-8b-instruct#accounts/test-account/deployments/dep\d+$`)),
					resource.TestCheckOutput("hardware", "1x NVIDIA_H100_80GB, FP8"),
				),
			},
			// The default environment gets a smaller ceiling, updated in place.
			{
				Config: useCaseConfig(t, mock.URL, "serve-model"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dep, "max_replica_count", "1"),
					resource.TestCheckResourceAttr(dep, "annotations.custom/env", "dev"),
				),
			},
		},
	})
}

func TestAccUseCase_loraAdapters(t *testing.T) {
	mock := newMockFireworks(t)

	// terraform-plugin-testing reads state through a legacy shim that rejects
	// for_each instances with string keys (state_shim.go), even in its
	// post-test destroy. The published example keeps for_each; here it is
	// rewritten to the equivalent count so the provider side still runs.
	cfg := useCaseConfig(t, mock.URL, "lora-adapters")
	for old, repl := range map[string]string{
		"for_each = toset(var.lora_models)": "count = length(var.lora_models)",
		"model      = each.value":           "model      = var.lora_models[count.index]",
	} {
		if !strings.Contains(cfg, old) {
			t.Fatalf("lora-adapters example changed; update the rewrite of %q", old)
		}
		cfg = strings.Replace(cfg, old, repl, 1)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigVariables: config.Variables{"lora_models": config.ListVariable(
					config.StringVariable("accounts/test-account/models/support-bot-v1"),
					config.StringVariable("accounts/test-account/models/support-bot-v2"),
				)},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("fireworks_deployment.base", "enable_addons", "true"),
					resource.TestCheckResourceAttr("fireworks_deployment.base", "deployment_shape_version",
						"accounts/fireworks/deploymentShapes/un5mmc48/versions/vxkxsjgk"),
					resource.TestCheckResourceAttr("fireworks_deployed_model.adapter.0", "model",
						"accounts/test-account/models/support-bot-v1"),
					resource.TestCheckResourceAttrPair("fireworks_deployed_model.adapter.1", "deployment",
						"fireworks_deployment.base", "name"),
					resource.TestCheckResourceAttr("fireworks_deployed_model.adapter.1", "state", "DEPLOYED"),
				),
			},
		},
	})
}

func TestAccUseCase_integrationSecrets(t *testing.T) {
	srv := newMockFireworks(t)
	mock, ok := srv.Config.Handler.(*mockFireworks)
	if !ok {
		t.Fatalf("unexpected mock handler type %T", srv.Config.Handler)
	}
	vars := func(key string, version int) config.Variables {
		return config.Variables{
			"wandb_api_key":         config.StringVariable(key),
			"wandb_api_key_version": config.IntegerVariable(version),
		}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_11_0),
		},
		Steps: []resource.TestStep{
			{
				Config:          useCaseConfig(t, srv.URL, "integration-secrets"),
				ConfigVariables: vars("key-one", 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("fireworks_secret.wandb", "value"),
					resource.TestCheckNoResourceAttr("fireworks_secret.wandb", "value_wo"),
					func(*terraform.State) error { return mockSecretValueIs(mock, "wandb", "key-one") },
				),
			},
			// Rotation: bumping the version pushes the new key.
			{
				Config:          useCaseConfig(t, srv.URL, "integration-secrets"),
				ConfigVariables: vars("key-two", 2),
				Check:           func(*terraform.State) error { return mockSecretValueIs(mock, "wandb", "key-two") },
			},
		},
	})
}
