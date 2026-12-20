package client

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Deployment states reported by the API.
const (
	DeploymentStateCreating = "CREATING"
	DeploymentStateReady    = "READY"
	DeploymentStateUpdating = "UPDATING"
	DeploymentStateDeleting = "DELETING"
	DeploymentStateFailed   = "FAILED"
	DeploymentStateDeleted  = "DELETED"
)

// Deployment mirrors the gatewayDeployment API object. Pointers distinguish
// "unset" from zero values (e.g. minReplicaCount: 0 is meaningful).
type Deployment struct {
	Name             string     `json:"name,omitempty"`
	DisplayName      string     `json:"displayName,omitempty"`
	Description      string     `json:"description,omitempty"`
	BaseModel        string     `json:"baseModel,omitempty"`
	MinReplicaCount  *int64     `json:"minReplicaCount,omitempty"`
	MaxReplicaCount  *int64     `json:"maxReplicaCount,omitempty"`
	AcceleratorType  string     `json:"acceleratorType,omitempty"`
	AcceleratorCount *int64     `json:"acceleratorCount,omitempty"`
	Precision        string     `json:"precision,omitempty"`
	Placement        *Placement `json:"placement,omitempty"`
	EnableAddons     *bool      `json:"enableAddons,omitempty"`
	// Annotations is a pointer so an empty map can be sent to clear them.
	Annotations *map[string]string `json:"annotations,omitempty"`

	// DeploymentShape takes a shape name or "default" on create. The API
	// replaces it with the resolved shape version name.
	DeploymentShape string `json:"deploymentShape,omitempty"`

	// Read-only.
	State      string `json:"state,omitempty"`
	CreateTime string `json:"createTime,omitempty"`
}

// DefaultDeploymentShape asks the API to pick a validated shape for the base
// model. Only accepted on create.
const DefaultDeploymentShape = "default"

// CustomAnnotationPrefix is required on annotation keys written through the
// API; other keys are reserved for Fireworks.
const CustomAnnotationPrefix = "custom/"

// RegionUnspecified is what the API reports as placement.region when no
// region was requested.
const RegionUnspecified = "REGION_UNSPECIFIED"

type Placement struct {
	Region      string   `json:"region,omitempty"`
	MultiRegion string   `json:"multiRegion,omitempty"`
	Regions     []string `json:"regions,omitempty"`
}

// CreateDeploymentOptions are query parameters for CreateDeployment.
type CreateDeploymentOptions struct {
	// AcceptShapelessRisk creates the deployment without a shape. It can't be
	// combined with DeploymentShape.
	AcceptShapelessRisk bool
}

func (c *Client) deploymentsPath() string {
	return fmt.Sprintf("/v1/accounts/%s/deployments", c.accountID)
}

func (c *Client) deploymentPath(id string) string {
	return c.deploymentsPath() + "/" + id
}

func (c *Client) CreateDeployment(ctx context.Context, dep *Deployment, opts CreateDeploymentOptions) (*Deployment, error) {
	var out Deployment
	path := c.deploymentsPath()
	if opts.AcceptShapelessRisk {
		path += "?acceptShapelessRisk=true"
	}
	if err := c.do(ctx, http.MethodPost, path, dep, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetDeployment(ctx context.Context, id string) (*Deployment, error) {
	var out Deployment
	if err := c.do(ctx, http.MethodGet, c.deploymentPath(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateDeployment(ctx context.Context, id string, dep *Deployment) (*Deployment, error) {
	var out Deployment
	if err := c.do(ctx, http.MethodPatch, c.deploymentPath(id), dep, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteDeployment(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, c.deploymentPath(id), nil, nil)
}

// WaitForDeploymentReady polls until the deployment reaches READY, returning
// the final object. FAILED is terminal and returns an error.
func (c *Client) WaitForDeploymentReady(ctx context.Context, id string) (*Deployment, error) {
	for {
		dep, err := c.GetDeployment(ctx, id)
		if err != nil {
			return nil, err
		}
		switch dep.State {
		case DeploymentStateReady:
			return dep, nil
		case DeploymentStateFailed:
			return nil, fmt.Errorf("deployment %s entered FAILED state", id)
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("timed out waiting for deployment %s to become READY (last state: %s)", id, dep.State)
		case <-time.After(5 * time.Second):
		}
	}
}

// WaitForDeploymentGone polls until the deployment is deleted.
func (c *Client) WaitForDeploymentGone(ctx context.Context, id string) error {
	for {
		dep, err := c.GetDeployment(ctx, id)
		if err != nil {
			if IsNotFound(err) {
				return nil
			}
			return err
		}
		if dep.State == DeploymentStateDeleted {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for deployment %s to be deleted (last state: %s)", id, dep.State)
		case <-time.After(5 * time.Second):
		}
	}
}
