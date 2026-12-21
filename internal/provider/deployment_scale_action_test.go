package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

// Actions need Terraform 1.14; on older versions these tests are skipped.
var actionVersionChecks = []tfversion.TerraformVersionCheck{
	tfversion.SkipBelow(tfversion.Version1_14_0),
}

func scaleActionConfig(mockURL, displayName string, replicas int) string {
	return testProviderConfig(mockURL) + fmt.Sprintf(`
resource "fireworks_deployment" "test" {
  base_model   = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  display_name = %q

  lifecycle {
    action_trigger {
      events  = [after_create, after_update]
      actions = [action.fireworks_deployment_scale.test]
    }
  }
}

action "fireworks_deployment_scale" "test" {
  config {
    deployment_id = fireworks_deployment.test.id
    replica_count = %d
  }
}`, displayName, replicas)
}

// checkScaled asserts that the mock received a :scale request for the
// deployment in state, and that the last one asked for want replicas.
func checkScaled(mock *mockFireworks, want int64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["fireworks_deployment.test"]
		if !ok {
			return fmt.Errorf("fireworks_deployment.test not in state")
		}
		id := rs.Primary.Attributes["id"]
		mock.mu.Lock()
		defer mock.mu.Unlock()
		got, ok := mock.scaled[id]
		if !ok {
			return fmt.Errorf("no scale request received for deployment %q", id)
		}
		if got != want {
			return fmt.Errorf("deployment %q scaled to %d, want %d", id, got, want)
		}
		return nil
	}
}

func TestAccDeploymentScaleAction(t *testing.T) {
	srv := newMockFireworks(t)
	mock, ok := srv.Config.Handler.(*mockFireworks)
	if !ok {
		t.Fatalf("unexpected mock handler type %T", srv.Config.Handler)
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   actionVersionChecks,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Runs after create, with an explicit zero.
			{
				Config: scaleActionConfig(srv.URL, "first", 0),
				Check:  checkScaled(mock, 0),
			},
			// Runs again after an update, with a new count.
			{
				Config: scaleActionConfig(srv.URL, "second", 2),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkScaled(mock, 2),
					// The action leaves the deployment's own settings alone.
					resource.TestCheckResourceAttr("fireworks_deployment.test", "min_replica_count", "0"),
					resource.TestCheckResourceAttr("fireworks_deployment.test", "max_replica_count", "1"),
				),
			},
		},
	})
}

func TestAccDeploymentScaleAction_errors(t *testing.T) {
	srv := newMockFireworks(t)

	config := func(id string, replicas int) string {
		return testProviderConfig(srv.URL) + fmt.Sprintf(`
resource "terraform_data" "trigger" {
  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.fireworks_deployment_scale.test]
    }
  }
}

action "fireworks_deployment_scale" "test" {
  config {
    deployment_id = %q
    replica_count = %d
  }
}`, id, replicas)
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   actionVersionChecks,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config("some-deployment", -1),
				ExpectError: regexp.MustCompile(`replica_count can't be negative, got -1`),
			},
			{
				Config:      config("does-not-exist", 0),
				ExpectError: regexp.MustCompile(`(?s)Error scaling deployment.*HTTP 404.*does-not-exist not found`),
			},
		},
	})
}

// Declaring actions must not scale anything during a normal apply: they
// only run when invoked or triggered.
func TestAccUseCase_scaleNow(t *testing.T) {
	srv := newMockFireworks(t)
	mock, ok := srv.Config.Handler.(*mockFireworks)
	if !ok {
		t.Fatalf("unexpected mock handler type %T", srv.Config.Handler)
	}
	const dep = "fireworks_deployment.llama"

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   actionVersionChecks,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: useCaseConfig(t, srv.URL, "scale-now"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dep, "min_replica_count", "0"),
					resource.TestCheckResourceAttr(dep, "max_replica_count", "2"),
					resource.TestCheckResourceAttr(dep, "autoscaling_policy.scale_to_zero_window", "1h"),
					func(*terraform.State) error {
						mock.mu.Lock()
						defer mock.mu.Unlock()
						if len(mock.scaled) != 0 {
							return fmt.Errorf("apply sent scale requests without an invoke: %v", mock.scaled)
						}
						return nil
					},
				),
			},
		},
	})
}

// The request has to carry replicaCount even when it is zero: a body
// without it would not ask for scale-to-zero.
func TestScaleDeploymentRequest(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotMethod, gotPath, gotBody = r.Method, r.URL.Path, string(body)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := client.New(srv.URL, "acct", "key")
	if err := c.ScaleDeployment(context.Background(), "dep1", 0); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPatch {
		t.Errorf("method = %s, want PATCH", gotMethod)
	}
	if want := "/v1/accounts/acct/deployments/dep1:scale"; gotPath != want {
		t.Errorf("path = %s, want %s", gotPath, want)
	}
	if want := `{"replicaCount":0}`; gotBody != want {
		t.Errorf("body = %s, want %s", gotBody, want)
	}
}
