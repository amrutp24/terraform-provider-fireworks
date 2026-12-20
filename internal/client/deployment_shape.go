package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// CapabilityMultiLoRA marks a shape version that can serve LoRA addons.
const CapabilityMultiLoRA = "MULTI_LORA"

// DeploymentShape mirrors the read side of the gatewayDeploymentShape object.
type DeploymentShape struct {
	Name             string `json:"name,omitempty"`
	DisplayName      string `json:"displayName,omitempty"`
	BaseModel        string `json:"baseModel,omitempty"`
	AcceleratorType  string `json:"acceleratorType,omitempty"`
	AcceleratorCount *int64 `json:"acceleratorCount,omitempty"`
	Precision        string `json:"precision,omitempty"`
	PresetType       string `json:"presetType,omitempty"`
}

// DeploymentShapeVersion is a validated snapshot of a shape. Its name can be
// passed as a deployment's deploymentShape.
type DeploymentShapeVersion struct {
	Name            string          `json:"name,omitempty"`
	Snapshot        DeploymentShape `json:"snapshot"`
	Validated       bool            `json:"validated,omitempty"`
	LatestValidated bool            `json:"latestValidated,omitempty"`
	Capabilities    []string        `json:"capabilities,omitempty"`
}

type shapeVersionList struct {
	DeploymentShapeVersions []DeploymentShapeVersion `json:"deploymentShapeVersions"`
}

type matchShapesRequest struct {
	CreateDeploymentRequest struct {
		Deployment *Deployment `json:"deployment"`
	} `json:"createDeploymentRequest"`
}

// MatchDeploymentShapeVersions returns the latest validated shape versions
// that can serve baseModel, in the API's order (the first is the one
// deploymentShape "default" resolves to). With enableAddons, only shapes that
// support LoRA addons are returned.
func (c *Client) MatchDeploymentShapeVersions(ctx context.Context, baseModel string, enableAddons bool) ([]DeploymentShapeVersion, error) {
	var req matchShapesRequest
	req.CreateDeploymentRequest.Deployment = &Deployment{BaseModel: baseModel}
	if enableAddons {
		req.CreateDeploymentRequest.Deployment.EnableAddons = &enableAddons
	}
	var out shapeVersionList
	path := fmt.Sprintf("/v1/accounts/%s/deploymentShapeVersions:match", c.accountID)
	if err := c.do(ctx, http.MethodPost, path, &req, &out); err != nil {
		return nil, err
	}
	return out.DeploymentShapeVersions, nil
}

// GetDeploymentShape reads a shape by its full name, e.g.
// accounts/fireworks/deploymentShapes/my-shape. Public shapes live under the
// account that published them.
func (c *Client) GetDeploymentShape(ctx context.Context, name string) (*DeploymentShape, error) {
	if !strings.HasPrefix(name, "accounts/") {
		return nil, fmt.Errorf("deployment shape name must look like accounts/<account>/deploymentShapes/<id>, got %q", name)
	}
	var out DeploymentShape
	if err := c.do(ctx, http.MethodGet, "/v1/"+name, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// LatestValidatedShapeVersion returns the shape's latest validated version, or
// a 404 APIError if it has none.
func (c *Client) LatestValidatedShapeVersion(ctx context.Context, name string) (*DeploymentShapeVersion, error) {
	q := url.Values{"filter": {"latest_validated=true"}}
	var out shapeVersionList
	if err := c.do(ctx, http.MethodGet, "/v1/"+name+"/versions?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	for i := range out.DeploymentShapeVersions {
		if out.DeploymentShapeVersions[i].LatestValidated {
			return &out.DeploymentShapeVersions[i], nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Body: fmt.Sprintf("deployment shape %s has no validated version", name)}
}
