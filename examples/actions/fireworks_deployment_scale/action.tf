# Stop a deployment's replicas now instead of waiting for the scale-to-zero
# window.
action "fireworks_deployment_scale" "stop" {
  config {
    deployment_id = fireworks_deployment.llama.id
    replica_count = 0
  }
}
