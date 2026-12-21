# Worst case and idle cost of a deployment on one H100, up to 4 replicas.
data "fireworks_cost_estimate" "llama" {
  accelerator_type  = "NVIDIA_H100_80GB"
  min_replica_count = 0
  max_replica_count = 4
}

output "worst_case_monthly_usd" {
  value = data.fireworks_cost_estimate.llama.max_monthly_usd
}

# A GPU without a published rate, or a negotiated price: supply the rate.
data "fireworks_cost_estimate" "reserved" {
  accelerator_type    = "NVIDIA_A100_80GB"
  gpu_hourly_rate_usd = 2.90
  max_replica_count   = 2
}
