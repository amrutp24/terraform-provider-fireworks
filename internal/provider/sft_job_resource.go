package provider

import (
	"context"
	"fmt"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &SFTJobResource{}
	_ resource.ResourceWithConfigure   = &SFTJobResource{}
	_ resource.ResourceWithImportState = &SFTJobResource{}
)

func NewSFTJobResource() resource.Resource {
	return &SFTJobResource{}
}

// SFTJobResource manages a supervised fine-tuning job. Jobs are immutable
// once created and run asynchronously; every attribute change forces
// replacement. Track progress via the state attribute on refresh.
type SFTJobResource struct {
	client *client.Client
}

type SFTJobResourceModel struct {
	ID                types.String  `tfsdk:"id"`
	Name              types.String  `tfsdk:"name"`
	DisplayName       types.String  `tfsdk:"display_name"`
	Dataset           types.String  `tfsdk:"dataset"`
	BaseModel         types.String  `tfsdk:"base_model"`
	WarmStartFrom     types.String  `tfsdk:"warm_start_from"`
	OutputModel       types.String  `tfsdk:"output_model"`
	EvaluationDataset types.String  `tfsdk:"evaluation_dataset"`
	Epochs            types.Int64   `tfsdk:"epochs"`
	LearningRate      types.Float64 `tfsdk:"learning_rate"`
	LoraRank          types.Int64   `tfsdk:"lora_rank"`
	BatchSize         types.Int64   `tfsdk:"batch_size"`
	MaxContextLength  types.Int64   `tfsdk:"max_context_length"`
	EarlyStop         types.Bool    `tfsdk:"early_stop"`
	State             types.String  `tfsdk:"state"`
	CreateTime        types.String  `tfsdk:"create_time"`
	CompletedTime     types.String  `tfsdk:"completed_time"`
}

func (r *SFTJobResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_supervised_fine_tuning_job"
}

func (r *SFTJobResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	replaceString := []planmodifier.String{stringplanmodifier.RequiresReplace()}

	resp.Schema = schema.Schema{
		Description: "A supervised fine-tuning job. Jobs run asynchronously and are immutable; " +
			"changes force replacement. Running a job incurs training costs on your Fireworks account. " +
			"Destroying a job that is still queued or running cancels it before deleting it.",
		MarkdownDescription: "~> **Deprecated.** Fireworks no longer accepts new managed fine-tuning jobs; see the " +
			"[migration guide](https://docs.fireworks.ai/fine-tuning/migrate-from-managed-training). Existing jobs " +
			"can still be read, imported, cancelled and deleted.\n\n" +
			"A supervised fine-tuning job. Jobs run asynchronously and are immutable; changes force replacement. " +
			"Running a job incurs training costs on your Fireworks account. Destroying a job that is still queued " +
			"or running cancels it before deleting it.",
		DeprecationMessage: "Fireworks no longer accepts new managed fine-tuning jobs; see " +
			"https://docs.fireworks.ai/fine-tuning/migrate-from-managed-training. Existing jobs can still be read, " +
			"imported, cancelled and deleted. This resource may be removed in a future major version.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Job ID (last segment of the resource name).",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Full resource name, e.g. accounts/my-account/supervisedFineTuningJobs/abc123.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				Description:   "Human-readable name.",
				Optional:      true,
				PlanModifiers: replaceString,
			},
			"dataset": schema.StringAttribute{
				Description:   "Training dataset, e.g. accounts/my-account/datasets/my-dataset.",
				Required:      true,
				PlanModifiers: replaceString,
			},
			"base_model": schema.StringAttribute{
				Description:   "Base model to fine-tune, e.g. accounts/fireworks/models/llama-v3p1-8b-instruct. Exactly one of base_model or warm_start_from must be set.",
				Optional:      true,
				PlanModifiers: replaceString,
			},
			"warm_start_from": schema.StringAttribute{
				Description:   "Existing fine-tuned model to continue training from. Exactly one of base_model or warm_start_from must be set.",
				Optional:      true,
				PlanModifiers: replaceString,
			},
			"output_model": schema.StringAttribute{
				Description: "Name for the resulting model. Generated by the API when omitted.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"evaluation_dataset": schema.StringAttribute{
				Description:   "Dataset used for evaluation during training.",
				Optional:      true,
				PlanModifiers: replaceString,
			},
			"epochs": schema.Int64Attribute{
				Description: "Number of training epochs.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"learning_rate": schema.Float64Attribute{
				Description: "Learning rate.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Float64{
					float64planmodifier.RequiresReplace(),
					float64planmodifier.UseStateForUnknown(),
				},
			},
			"lora_rank": schema.Int64Attribute{
				Description: "LoRA rank.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"batch_size": schema.Int64Attribute{
				Description: "Training batch size.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"max_context_length": schema.Int64Attribute{
				Description: "Maximum context length used during training.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"early_stop": schema.BoolAttribute{
				Description: "Stop training early when evaluation loss stops improving.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"state": schema.StringAttribute{
				Description: "Job state (JOB_STATE_CREATING, JOB_STATE_RUNNING, JOB_STATE_COMPLETED, JOB_STATE_FAILED, JOB_STATE_CANCELLED).",
				Computed:    true,
			},
			"create_time": schema.StringAttribute{
				Description: "Creation timestamp (RFC 3339).",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"completed_time": schema.StringAttribute{
				Description: "Completion timestamp (RFC 3339), empty while the job is running.",
				Computed:    true,
			},
		},
	}
}

func (r *SFTJobResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T.", req.ProviderData),
		)
		return
	}
	r.client = c
}

func (m *SFTJobResourceModel) fromAPI(job *client.SupervisedFineTuningJob) {
	m.ID = types.StringValue(client.ResourceID(job.Name))
	m.Name = types.StringValue(job.Name)
	m.Dataset = types.StringValue(job.Dataset)
	m.State = types.StringValue(job.State)
	m.CreateTime = types.StringValue(job.CreateTime)
	m.CompletedTime = types.StringValue(job.CompletedTime)

	// Optional attributes: only overwrite when the API reports a value.
	if job.DisplayName != "" || !m.DisplayName.IsNull() {
		m.DisplayName = stringOrNull(job.DisplayName)
	}
	if job.BaseModel != "" || !m.BaseModel.IsNull() {
		m.BaseModel = stringOrNull(job.BaseModel)
	}
	if job.WarmStartFrom != "" || !m.WarmStartFrom.IsNull() {
		m.WarmStartFrom = stringOrNull(job.WarmStartFrom)
	}
	if job.EvaluationDataset != "" || !m.EvaluationDataset.IsNull() {
		m.EvaluationDataset = stringOrNull(job.EvaluationDataset)
	}

	// Optional+computed attributes always take the server's value.
	m.OutputModel = stringOrNull(job.OutputModel)
	m.Epochs = int64OrNull(job.Epochs)
	m.LearningRate = float64OrNull(job.LearningRate)
	m.LoraRank = int64OrNull(job.LoraRank)
	m.BatchSize = int64OrNull(job.BatchSize)
	m.MaxContextLength = int64OrNull(job.MaxContextLength)
	m.EarlyStop = types.BoolValue(job.EarlyStop)
}

func float64OrNull(v *float64) types.Float64 {
	if v == nil {
		return types.Float64Null()
	}
	return types.Float64Value(*v)
}

func (r *SFTJobResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data SFTJobResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	hasBase := !data.BaseModel.IsNull() && data.BaseModel.ValueString() != ""
	hasWarm := !data.WarmStartFrom.IsNull() && data.WarmStartFrom.ValueString() != ""
	if hasBase == hasWarm {
		resp.Diagnostics.AddError(
			"Invalid fine-tuning job configuration",
			"Exactly one of base_model or warm_start_from must be set.",
		)
		return
	}

	job := &client.SupervisedFineTuningJob{
		DisplayName:       data.DisplayName.ValueString(),
		Dataset:           data.Dataset.ValueString(),
		BaseModel:         data.BaseModel.ValueString(),
		WarmStartFrom:     data.WarmStartFrom.ValueString(),
		EvaluationDataset: data.EvaluationDataset.ValueString(),
	}
	if !data.OutputModel.IsNull() && !data.OutputModel.IsUnknown() {
		job.OutputModel = data.OutputModel.ValueString()
	}
	if !data.Epochs.IsNull() && !data.Epochs.IsUnknown() {
		job.Epochs = data.Epochs.ValueInt64Pointer()
	}
	if !data.LearningRate.IsNull() && !data.LearningRate.IsUnknown() {
		job.LearningRate = data.LearningRate.ValueFloat64Pointer()
	}
	if !data.LoraRank.IsNull() && !data.LoraRank.IsUnknown() {
		job.LoraRank = data.LoraRank.ValueInt64Pointer()
	}
	if !data.BatchSize.IsNull() && !data.BatchSize.IsUnknown() {
		job.BatchSize = data.BatchSize.ValueInt64Pointer()
	}
	if !data.MaxContextLength.IsNull() && !data.MaxContextLength.IsUnknown() {
		job.MaxContextLength = data.MaxContextLength.ValueInt64Pointer()
	}
	if !data.EarlyStop.IsNull() && !data.EarlyStop.IsUnknown() {
		job.EarlyStop = data.EarlyStop.ValueBool()
	}

	out, err := r.client.CreateSupervisedFineTuningJob(ctx, job)
	if err != nil {
		resp.Diagnostics.AddError("Error creating fine-tuning job", err.Error())
		return
	}

	data.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SFTJobResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data SFTJobResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	job, err := r.client.GetSupervisedFineTuningJob(ctx, data.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading fine-tuning job", err.Error())
		return
	}

	data.fromAPI(job)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Update is never called: every attribute is Required/RequiresReplace or
// Computed, so changes always plan as replacement.
func (r *SFTJobResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data SFTJobResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SFTJobResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data SFTJobResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := data.ID.ValueString()
	if err := r.cancelIfActive(ctx, id); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error cancelling fine-tuning job", err.Error())
		return
	}

	if err := r.client.DeleteSupervisedFineTuningJob(ctx, id); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting fine-tuning job", err.Error())
	}
}

// cancelIfActive cancels the job if it is still queued or training, so that
// removing it from state never leaves a run going. Only a not-found from a
// read means the job is gone; a failed cancel on a job that is still active
// is returned as an error that IsNotFound does not match.
func (r *SFTJobResource) cancelIfActive(ctx context.Context, id string) error {
	job, err := r.client.GetSupervisedFineTuningJob(ctx, id)
	if err != nil {
		return err
	}
	if !client.SFTJobIsActive(job.State) {
		return nil
	}

	cancelErr := r.client.CancelSupervisedFineTuningJob(ctx, id)
	if cancelErr == nil {
		return nil
	}
	// The job may have finished between the read and the cancel.
	job, err = r.client.GetSupervisedFineTuningJob(ctx, id)
	if err != nil {
		return err
	}
	if client.SFTJobIsActive(job.State) {
		return fmt.Errorf("job %s may still be running (state %s); cancel failed: %v", id, job.State, cancelErr)
	}
	return nil
}

func (r *SFTJobResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
