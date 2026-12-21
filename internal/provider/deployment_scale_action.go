package provider

import (
	"context"
	"fmt"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ action.Action                   = &DeploymentScaleAction{}
	_ action.ActionWithConfigure      = &DeploymentScaleAction{}
	_ action.ActionWithValidateConfig = &DeploymentScaleAction{}
)

func NewDeploymentScaleAction() action.Action {
	return &DeploymentScaleAction{}
}

// DeploymentScaleAction asks Fireworks to scale a deployment to a given
// number of replicas now. With 0 it stops the replicas without waiting for
// the scale-to-zero window.
type DeploymentScaleAction struct {
	client *client.Client
}

type DeploymentScaleActionModel struct {
	DeploymentID types.String `tfsdk:"deployment_id"`
	ReplicaCount types.Int64  `tfsdk:"replica_count"`
}

func (a *DeploymentScaleAction) Metadata(ctx context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_deployment_scale"
}

func (a *DeploymentScaleAction) Schema(ctx context.Context, req action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Asks Fireworks to scale a deployment to a number of replicas now, the same request as " +
			"`firectl deployment scale`. With replica_count = 0 the replicas stop without waiting for the " +
			"scale-to-zero window. The action doesn't change min_replica_count, max_replica_count or " +
			"autoscaling_policy; Fireworks doesn't document how long the requested count holds before " +
			"autoscaling adjusts it. Needs Terraform 1.14 or later.",
		MarkdownDescription: "Asks Fireworks to scale a deployment to a number of replicas now, the same request " +
			"as `firectl deployment scale`. With `replica_count = 0` the replicas stop without waiting for the " +
			"scale-to-zero window.\n\n" +
			"The action doesn't change `min_replica_count`, `max_replica_count` or `autoscaling_policy`. " +
			"Fireworks doesn't document how long the requested count holds before autoscaling adjusts it, so " +
			"use the deployment's own settings for anything that has to last.\n\n" +
			"-> Actions need Terraform 1.14 or later. Run one with " +
			"`terraform apply -invoke=action.fireworks_deployment_scale.<name>`, or from a resource's " +
			"`action_trigger`.",
		Attributes: map[string]schema.Attribute{
			"deployment_id": schema.StringAttribute{
				Description: "ID of the deployment to scale.",
				Required:    true,
			},
			"replica_count": schema.Int64Attribute{
				Description: "Number of replicas to scale to. 0 stops all replicas.",
				Required:    true,
			},
		},
	}
}

func (a *DeploymentScaleAction) Configure(ctx context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Action Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T.", req.ProviderData),
		)
		return
	}
	a.client = c
}

func (a *DeploymentScaleAction) ValidateConfig(ctx context.Context, req action.ValidateConfigRequest, resp *action.ValidateConfigResponse) {
	var data DeploymentScaleActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.ReplicaCount.IsNull() || data.ReplicaCount.IsUnknown() {
		return
	}
	if n := data.ReplicaCount.ValueInt64(); n < 0 {
		resp.Diagnostics.AddAttributeError(path.Root("replica_count"), "Invalid replica count",
			fmt.Sprintf("replica_count can't be negative, got %d.", n))
	}
}

func (a *DeploymentScaleAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var data DeploymentScaleActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if a.client == nil {
		resp.Diagnostics.AddError("Provider not configured", "The Fireworks provider has no API client for this action.")
		return
	}

	id := data.DeploymentID.ValueString()
	count := data.ReplicaCount.ValueInt64()

	resp.SendProgress(action.InvokeProgressEvent{
		Message: fmt.Sprintf("Scaling deployment %s to %d replicas", id, count),
	})
	if err := a.client.ScaleDeployment(ctx, id, count); err != nil {
		resp.Diagnostics.AddError("Error scaling deployment", err.Error())
		return
	}
	resp.SendProgress(action.InvokeProgressEvent{
		Message: fmt.Sprintf("Fireworks accepted the request to scale %s to %d replicas", id, count),
	})
}
