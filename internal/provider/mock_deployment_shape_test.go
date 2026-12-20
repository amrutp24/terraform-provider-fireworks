package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
)

// mockShapeCatalog mirrors what the real API returned on 2026-12-20: three
// FP8 H100 shapes for Llama 3.1 8B (throughput first, which is also what
// "default" resolves to) and one multi-LoRA shape for Mistral 7B.
var mockShapeCatalog = map[string][]client.DeploymentShapeVersion{
	"accounts/fireworks/models/llama-v3p1-8b-instruct": {
		mockShapeVersion("llama-v3p1-8b-instruct-throughput", "tzb1g9ok", "Llama 3.1 8B Instruct FP8 1x H100 Throughput",
			"accounts/fireworks/models/llama-v3p1-8b-instruct", "FP8", "THROUGHPUT"),
		mockShapeVersion("llama-v3p1-8b-instruct-minimal", "reyc3cot", "Llama 3.1 8B Instruct FP8 1x H100",
			"accounts/fireworks/models/llama-v3p1-8b-instruct", "FP8", "MINIMAL"),
		mockShapeVersion("llama-v3p1-8b-instruct-fast", "no16sh0m", "Llama 3.1 8B Instruct FP8 1x H100 Fast",
			"accounts/fireworks/models/llama-v3p1-8b-instruct", "FP8", "FAST"),
	},
	"accounts/fireworks/models/mistral-7b": {
		mockShapeVersion("un5mmc48", "vxkxsjgk", "Mistral 7B FP16 1x H100",
			"accounts/fireworks/models/mistral-7b", "FP16", "PRESET_TYPE_UNSPECIFIED",
			client.CapabilityMultiLoRA),
	},
}

// All the real shapes for these models run on one H100.
func mockShapeVersion(id, version, display, model, precision, preset string, caps ...string) client.DeploymentShapeVersion {
	one := int64(1)
	shapeName := "accounts/fireworks/deploymentShapes/" + id
	return client.DeploymentShapeVersion{
		Name: shapeName + "/versions/" + version,
		Snapshot: client.DeploymentShape{
			Name: shapeName, DisplayName: display, BaseModel: model,
			AcceleratorType: "NVIDIA_H100_80GB", AcceleratorCount: &one, Precision: precision, PresetType: preset,
		},
		Validated: true, LatestValidated: true, Capabilities: caps,
	}
}

func (m *mockFireworks) serveMatchShapes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CreateDeploymentRequest struct {
			Deployment client.Deployment `json:"deployment"`
		} `json:"createDeploymentRequest"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	dep := req.CreateDeploymentRequest.Deployment
	versions, ok := mockShapeCatalog[dep.BaseModel]
	if !ok {
		http.Error(w, fmt.Sprintf(`{"code":5,"message":"Model %s not found"}`, dep.BaseModel), http.StatusNotFound)
		return
	}
	// Real-API behavior: enableAddons keeps only MULTI_LORA shapes; other
	// deployment fields such as acceleratorType don't filter.
	out := []client.DeploymentShapeVersion{}
	for _, v := range versions {
		if dep.EnableAddons != nil && *dep.EnableAddons && !hasCapability(v, client.CapabilityMultiLoRA) {
			continue
		}
		out = append(out, v)
	}
	writeJSON(w, map[string]any{"deploymentShapeVersions": out, "totalSize": len(out)})
}

// serveShapes handles GET accounts/{acct}/deploymentShapes/{id} and
// GET .../{id}/versions?filter=latest_validated=true.
func (m *mockFireworks) serveShapes(w http.ResponseWriter, r *http.Request, parts []string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	shapeName := strings.Join(parts[1:5], "/")
	var found *client.DeploymentShapeVersion
	for _, versions := range mockShapeCatalog {
		for i := range versions {
			if versions[i].Snapshot.Name == shapeName {
				found = &versions[i]
			}
		}
	}
	if found == nil {
		http.NotFound(w, r)
		return
	}
	switch {
	case len(parts) == 5:
		writeJSON(w, found.Snapshot)
	case len(parts) == 6 && parts[5] == "versions":
		if r.URL.Query().Get("filter") != "latest_validated=true" {
			http.Error(w, `{"code":3,"message":"mock only supports filter=latest_validated=true"}`, http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"deploymentShapeVersions": []client.DeploymentShapeVersion{*found}})
	default:
		http.NotFound(w, r)
	}
}

func hasCapability(v client.DeploymentShapeVersion, c string) bool {
	for _, got := range v.Capabilities {
		if got == c {
			return true
		}
	}
	return false
}
