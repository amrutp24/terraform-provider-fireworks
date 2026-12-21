package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"fireworks": providerserver.NewProtocol6WithError(New("test")()),
}

// mockFireworks is an in-memory implementation of the Fireworks control-plane
// endpoints the provider uses, so acceptance tests run without credentials.
type mockFireworks struct {
	mu          sync.Mutex
	nextID      int
	deployments map[string]*client.Deployment
	datasets    map[string]*client.Dataset
	sftJobs     map[string]*client.SupervisedFineTuningJob
	models      map[string]*client.Model
	secrets     map[string]*client.Secret
	// scaled records the replica count last requested through :scale.
	scaled map[string]int64
	// mergeAutoscaling makes an update merge the autoscaling policy into the
	// stored one instead of replacing it. The docs don't say which the API does.
	mergeAutoscaling bool

	deployedModels map[string]*client.DeployedModel
}

func newMockFireworks(t *testing.T) *httptest.Server {
	m := &mockFireworks{
		deployments: map[string]*client.Deployment{},
		datasets:    map[string]*client.Dataset{},
		sftJobs:     map[string]*client.SupervisedFineTuningJob{},
		models: map[string]*client.Model{
			// Seeded model for data source tests.
			"llama-test": {
				Name:        "accounts/test-account/models/llama-test",
				DisplayName: "Llama Test",
				State:       "READY",
				Kind:        "HF_BASE_MODEL",
				CreateTime:  "2026-07-05T00:00:00Z",
			},
		},
	}
	m.deployedModels = map[string]*client.DeployedModel{}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	return srv
}

func (m *mockFireworks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer test-key" {
		http.Error(w, `{"error":"unauthenticated"}`, http.StatusUnauthorized)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Paths: /v1/accounts/test-account/{deployments|datasets}[/{id}]
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	// Public shapes are read under the publishing account, not ours.
	if len(parts) >= 5 && parts[0] == "v1" && parts[1] == "accounts" && parts[3] == "deploymentShapes" {
		m.serveShapes(w, r, parts)
		return
	}
	if len(parts) < 4 || parts[0] != "v1" || parts[1] != "accounts" || parts[2] != "test-account" {
		http.NotFound(w, r)
		return
	}
	collection := parts[3]
	id := ""
	if len(parts) > 4 {
		id = parts[4]
	}

	switch collection {
	case "deployments":
		m.serveDeployments(w, r, id)
	case "datasets":
		m.serveDatasets(w, r, id)
	case "supervisedFineTuningJobs":
		m.serveSFTJobs(w, r, id)
	case "models":
		m.serveModels(w, r, id)
	case "secrets":
		m.serveSecrets(w, r, id)
	case "deployedModels":
		m.serveDeployedModels(w, r, id)
	case "deploymentShapeVersions:match":
		m.serveMatchShapes(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (m *mockFireworks) serveDeployments(w http.ResponseWriter, r *http.Request, id string) {
	// PATCH {id}:scale sets the replica count (route verified on the real API).
	if depID, ok := strings.CutSuffix(id, ":scale"); ok {
		m.serveScale(w, r, depID)
		return
	}
	switch {
	case r.Method == http.MethodPost && id == "":
		var dep client.Deployment
		_ = json.NewDecoder(r.Body).Decode(&dep)
		if quantizedWithAddons(&dep) {
			http.Error(w, `{"code":3,"message":"addons cannot be enabled with quantized precisions (FP8/FP4)"}`, http.StatusBadRequest)
			return
		}
		// Real-API rules (verified 2026-11-10): a shape or the shapeless opt-in
		// is required, and the two are mutually exclusive.
		shapeless := r.URL.Query().Get("acceptShapelessRisk") == "true"
		switch {
		case dep.DeploymentShape == "" && !shapeless:
			http.Error(w, `{"code":3,"message":"this deployment must either specify a shape or explicitly opt-in to the risks of shapeless deployments"}`, http.StatusBadRequest)
			return
		case dep.DeploymentShape != "" && shapeless:
			http.Error(w, `{"code":3,"message":"acceptShapelessRisk is mutually exclusive with deploymentShape"}`, http.StatusBadRequest)
			return
		case shapeless && dep.AcceleratorType == "":
			http.Error(w, `{"code":3,"message":"accelerator_type must be specified for non-embeddings engines"}`, http.StatusBadRequest)
			return
		}
		if bad := nonCustomAnnotation(dep.Annotations); bad != "" {
			http.Error(w, fmt.Sprintf(`{"code":7,"message":"tag key %q is not customer-writable; tag keys must start with \"custom/\""}`, bad), http.StatusForbidden)
			return
		}
		dep.Annotations = withSystemAnnotation(dep.Annotations, nil)
		if msg := applyMockAutoscaling(&dep, nil, false); msg != "" {
			http.Error(w, fmt.Sprintf(`{"code":3,"message":%q}`, msg), http.StatusBadRequest)
			return
		}
		dep.DeploymentShape = resolveMockShape(dep.DeploymentShape)
		m.nextID++
		depID := fmt.Sprintf("dep%d", m.nextID)
		dep.Name = "accounts/test-account/deployments/" + depID
		dep.State = client.DeploymentStateReady // skip CREATING to keep tests fast
		dep.CreateTime = "2026-07-05T00:00:00Z"
		applyDeploymentDefaults(&dep)
		m.deployments[depID] = &dep
		writeJSON(w, &dep)

	case r.Method == http.MethodGet && id != "":
		dep, ok := m.deployments[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, dep)

	case r.Method == http.MethodPatch && id != "":
		existing, ok := m.deployments[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		var patch client.Deployment
		_ = json.NewDecoder(r.Body).Decode(&patch)
		if quantizedWithAddons(&patch) {
			http.Error(w, `{"code":3,"message":"addons cannot be enabled with quantized precisions (FP8/FP4)"}`, http.StatusBadRequest)
			return
		}
		if patch.DeploymentShape == client.DefaultDeploymentShape {
			http.Error(w, `{"code":3,"message":"deploymentShape \"default\" is only accepted on create"}`, http.StatusBadRequest)
			return
		}
		patch.Name = existing.Name
		patch.CreateTime = existing.CreateTime
		patch.State = client.DeploymentStateReady
		if patch.DeploymentShape == "" {
			patch.DeploymentShape = existing.DeploymentShape
		} else {
			patch.DeploymentShape = resolveMockShape(patch.DeploymentShape)
		}
		if patch.Placement == nil {
			patch.Placement = existing.Placement
		}
		if bad := nonCustomAnnotation(patch.Annotations); bad != "" {
			http.Error(w, fmt.Sprintf(`{"code":7,"message":"tag key %q is not customer-writable; tag keys must start with \"custom/\""}`, bad), http.StatusForbidden)
			return
		}
		if patch.Annotations == nil {
			patch.Annotations = existing.Annotations
		} else {
			patch.Annotations = withSystemAnnotation(patch.Annotations, existing.Annotations)
		}
		if msg := applyMockAutoscaling(&patch, existing.AutoscalingPolicy, m.mergeAutoscaling); msg != "" {
			http.Error(w, fmt.Sprintf(`{"code":3,"message":%q}`, msg), http.StatusBadRequest)
			return
		}
		applyDeploymentDefaults(&patch)
		m.deployments[id] = &patch
		writeJSON(w, &patch)

	case r.Method == http.MethodDelete && id != "":
		if _, ok := m.deployments[id]; !ok {
			http.NotFound(w, r)
			return
		}
		delete(m.deployments, id)
		writeJSON(w, map[string]string{})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// applyDeploymentDefaults mimics documented server-side defaults.
func applyDeploymentDefaults(dep *client.Deployment) {
	if dep.MinReplicaCount == nil {
		zero := int64(0)
		dep.MinReplicaCount = &zero
	}
	if dep.MaxReplicaCount == nil {
		maxReplicas := *dep.MinReplicaCount
		if maxReplicas < 1 {
			maxReplicas = 1
		}
		dep.MaxReplicaCount = &maxReplicas
	}
	if dep.AcceleratorType == "" {
		dep.AcceleratorType = "NVIDIA_A100_80GB"
	}
	if dep.AcceleratorCount == nil {
		one := int64(1)
		dep.AcceleratorCount = &one
	}
	if dep.Precision == "" {
		dep.Precision = "FP16"
	}
	// The API returns enableAddons explicitly, false included.
	if dep.EnableAddons == nil {
		f := false
		dep.EnableAddons = &f
	}
	// With no region requested the API reports a global placement with an
	// unspecified region.
	if dep.Placement == nil || dep.Placement.Region == "" {
		dep.Placement = &client.Placement{MultiRegion: "GLOBAL", Region: client.RegionUnspecified}
	}
}

// resolveMockShape mimics the API replacing a shape name (or "default") with
// a shape version name.
func resolveMockShape(shape string) string {
	switch {
	case shape == "":
		return ""
	case shape == client.DefaultDeploymentShape:
		return "accounts/fireworks/deploymentShapes/mock-default/versions/v1"
	case strings.Contains(shape, "/versions/"):
		return shape
	default:
		return shape + "/versions/v1"
	}
}

// quantizedWithAddons reports a request the API rejects: FP8 and FP4
// precisions don't support addons.
func quantizedWithAddons(dep *client.Deployment) bool {
	if dep.EnableAddons == nil || !*dep.EnableAddons {
		return false
	}
	return dep.Precision == "FP8" || dep.Precision == "FP4"
}

func (m *mockFireworks) serveDatasets(w http.ResponseWriter, r *http.Request, id string) {
	switch {
	case r.Method == http.MethodPost && id == "":
		var req struct {
			Dataset   *client.Dataset `json:"dataset"`
			DatasetID string          `json:"datasetId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		ds := req.Dataset
		if ds == nil {
			ds = &client.Dataset{}
		}
		// Real-API rule (verified 2026-07-07): uploaded datasets (no
		// externalUrl) must declare exampleCount.
		if ds.ExternalURL == "" && ds.ExampleCount == 0 {
			http.Error(w, `{"code":9,"message":"error validating dataset: example_count is required for uploaded datasets"}`, http.StatusBadRequest)
			return
		}
		ds.Name = "accounts/test-account/datasets/" + req.DatasetID
		ds.State = "READY"
		if ds.Format == "" {
			ds.Format = "CHAT"
		}
		m.datasets[req.DatasetID] = ds
		writeJSON(w, ds)

	case r.Method == http.MethodGet && id != "":
		ds, ok := m.datasets[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, ds)

	case r.Method == http.MethodDelete && id != "":
		if _, ok := m.datasets[id]; !ok {
			http.NotFound(w, r)
			return
		}
		delete(m.datasets, id)
		writeJSON(w, map[string]string{})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (m *mockFireworks) serveSFTJobs(w http.ResponseWriter, r *http.Request, id string) {
	// Custom methods are addressed as {id}:{action}, e.g. sftj1:cancel.
	action := ""
	if i := strings.IndexByte(id, ':'); i >= 0 {
		id, action = id[:i], id[i+1:]
	}

	switch {
	case r.Method == http.MethodPost && id == "":
		var job client.SupervisedFineTuningJob
		_ = json.NewDecoder(r.Body).Decode(&job)
		m.nextID++
		jobID := fmt.Sprintf("sftj%d", m.nextID)
		job.Name = "accounts/test-account/supervisedFineTuningJobs/" + jobID
		job.State = client.JobStateRunning
		job.CreateTime = "2026-07-05T00:00:00Z"
		if job.OutputModel == "" {
			job.OutputModel = "accounts/test-account/models/" + jobID + "-model"
		}
		m.sftJobs[jobID] = &job
		writeJSON(w, &job)

	case r.Method == http.MethodGet && id != "" && action == "":
		job, ok := m.sftJobs[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, job)

	case r.Method == http.MethodPost && id != "" && action == "cancel":
		job, ok := m.sftJobs[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		job.State = client.JobStateCancelled
		writeJSON(w, map[string]string{})

	case r.Method == http.MethodDelete && id != "" && action == "":
		job, ok := m.sftJobs[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		// The docs don't say whether DELETE stops a running job. The mock
		// refuses it, so a destroy that skips the cancel fails the tests.
		if client.SFTJobIsActive(job.State) {
			http.Error(w, `{"code":9,"message":"mock: job is still active; cancel it before deleting"}`, http.StatusBadRequest)
			return
		}
		delete(m.sftJobs, id)
		writeJSON(w, map[string]string{})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (m *mockFireworks) serveModels(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet || id == "" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	model, ok := m.models[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, model)
}

func (m *mockFireworks) serveDeployedModels(w http.ResponseWriter, r *http.Request, id string) {
	switch {
	case r.Method == http.MethodPost && id == "":
		var dm client.DeployedModel
		_ = json.NewDecoder(r.Body).Decode(&dm)
		// Real-API rule: exactly one of serverless or deployment.
		serverless := dm.Serverless != nil && *dm.Serverless
		if serverless == (dm.Deployment != "") {
			http.Error(w, `{"code":3,"message":"exactly one of serverless or deployment must be set"}`, http.StatusBadRequest)
			return
		}
		if _, ok := m.deployments[client.ResourceID(dm.Deployment)]; dm.Deployment != "" && !ok {
			http.NotFound(w, r)
			return
		}
		m.nextID++
		dmID := fmt.Sprintf("dm%d", m.nextID)
		dm.Name = "accounts/test-account/deployedModels/" + dmID
		dm.State = client.DeployedModelStateDeployed // skip DEPLOYING to keep tests fast
		dm.CreateTime = "2026-07-05T00:00:00Z"
		// The first copy of a model becomes its default.
		if dm.Default == nil {
			first := true
			for _, other := range m.deployedModels {
				if other.Model == dm.Model {
					first = false
				}
			}
			dm.Default = &first
		}
		m.deployedModels[dmID] = &dm
		writeJSON(w, &dm)

	case r.Method == http.MethodGet && id != "":
		dm, ok := m.deployedModels[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, dm)

	case r.Method == http.MethodPatch && id != "":
		dm, ok := m.deployedModels[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		var upd client.DeployedModelUpdate
		_ = json.NewDecoder(r.Body).Decode(&upd)
		dm.DisplayName = upd.DisplayName
		dm.Description = upd.Description
		if upd.Default != nil {
			dm.Default = upd.Default
		}
		if upd.Public != nil {
			dm.Public = upd.Public
		}
		writeJSON(w, dm)

	case r.Method == http.MethodDelete && id != "":
		if _, ok := m.deployedModels[id]; !ok {
			http.NotFound(w, r)
			return
		}
		delete(m.deployedModels, id)
		writeJSON(w, map[string]string{})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// testProviderConfig points the provider at the mock server.
func testProviderConfig(mockURL string) string {
	return fmt.Sprintf(`
provider "fireworks" {
  api_key    = "test-key"
  account_id = "test-account"
  base_url   = %q
}
`, mockURL)
}
