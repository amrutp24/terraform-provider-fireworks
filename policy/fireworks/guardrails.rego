# Cost guardrails for Fireworks on-demand deployments.
#
# Run with Conftest against a plan in JSON form:
#
#   terraform plan -out=tfplan
#   terraform show -json tfplan > plan.json
#   conftest test plan.json --policy policy --namespace fireworks.guardrails
#
# Limits can be changed with a data file; see settings.example.yaml.
package fireworks.guardrails

default_settings := {
	# Addresses of deployments that may keep replicas running when idle.
	"allow_always_on": [],
	# Highest max_replica_count a deployment may have.
	"max_replica_count": 4,
	# Longest a deployment may sit idle before it scales to zero.
	"max_scale_to_zero_window": "1h",
	# Accelerator types deployments may use. Empty allows any.
	"allowed_accelerators": [],
	# Monthly budget for the plan's fireworks_cost_estimate results. null
	# turns the check off.
	"monthly_budget_usd": null,
}

default overrides := {}

overrides := data.fireworks_guardrails

settings := object.union(default_settings, overrides)

# Fireworks scales an idle deployment to zero after an hour unless
# autoscaling_policy says otherwise.
fireworks_default_window := "1h"

# Deployments the plan creates, changes or leaves as they are.
deployments contains rc if {
	some rc in input.resource_changes
	rc.type == "fireworks_deployment"
	rc.mode == "managed"
	rc.change.actions != ["delete"]
	is_object(rc.change.after)
}

# What each fireworks_deployment sets in configuration, by its address
# without count or for_each keys.
configured[addr] := exprs if {
	some path, node
	walk(input.configuration, [path, node])
	is_object(node)
	node.type == "fireworks_deployment"
	node.mode == "managed"
	modules := [sprintf("module.%s", [path[i + 1]]) |
		some i, part in path
		part == "module_calls"
	]
	addr := concat(".", array.concat(modules, [node.address]))
	exprs := object.get(node, "expressions", {})
}

# A value in the planned state, or null. The plan leaves out anything that
# isn't known until apply.
planned(rc, attr) := object.get(rc.change.after, attr, null)

config_address(rc) := regex.replace(rc.address, `\[[^\]]*\]`, "")

sets(rc, attr) if {
	attr in object.keys(configured[config_address(rc)])
}

# The plan only has the replica counts when the configuration sets them.
# Left out, Fireworks uses 0 for the minimum and max(minimum, 1) for the
# maximum. A count set from something not known until apply is undefined
# here, and reported as a warning below.
min_replicas(rc) := n if {
	n := rc.change.after.min_replica_count
	is_number(n)
} else := 0 if {
	not sets(rc, "min_replica_count")
}

max_replicas(rc) := n if {
	n := rc.change.after.max_replica_count
	is_number(n)
} else := max([min_replicas(rc), 1]) if {
	not sets(rc, "max_replica_count")
}

window_unknown(rc) if {
	rc.change.after_unknown.autoscaling_policy == true
	sets(rc, "autoscaling_policy")
}

idle_window(rc) := w if {
	w := rc.change.after.autoscaling_policy.scale_to_zero_window
	is_string(w)
} else := fireworks_default_window if {
	not window_unknown(rc)
}

always_on(rc) if min_replicas(rc) > 0

always_on_allowed(rc) if rc.address in settings.allow_always_on

always_on_allowed(rc) if config_address(rc) in settings.allow_always_on

accelerator_allowed(accelerator) if count(settings.allowed_accelerators) == 0

accelerator_allowed(accelerator) if accelerator in settings.allowed_accelerators

# Known results of fireworks_cost_estimate data sources.
estimates contains r if {
	some path, r
	walk(input.prior_state, [path, r])
	is_object(r)
	r.type == "fireworks_cost_estimate"
	r.mode == "data"
	is_number(r.values.max_monthly_usd)
}

# Estimates that are only read during apply.
deferred_estimates contains rc.address if {
	some rc in input.resource_changes
	rc.type == "fireworks_cost_estimate"
	rc.mode == "data"
}

worst_case_monthly_usd := sum([r.values.max_monthly_usd | some r in estimates])

deny contains msg if {
	some rc in deployments
	n := min_replicas(rc)
	n > 0
	not always_on_allowed(rc)
	msg := sprintf(
		"%s keeps replicas running when idle (min_replica_count = %v). Set it to 0, or add the address to allow_always_on.",
		[rc.address, n],
	)
}

# The idle window matters unless the deployment is known to be always on.
# That includes a minimum that isn't known until apply: whichever way it
# turns out, a long window is then a problem.
deny contains msg if {
	some rc in deployments
	not always_on(rc)
	w := idle_window(rc)
	time.parse_duration_ns(w) > time.parse_duration_ns(settings.max_scale_to_zero_window)
	msg := sprintf(
		"%s waits %s before scaling to zero (scale_to_zero_window), over the limit of %s.",
		[rc.address, w, settings.max_scale_to_zero_window],
	)
}

deny contains msg if {
	some rc in deployments
	n := max_replicas(rc)
	n > settings.max_replica_count
	msg := sprintf(
		"%s can scale to %v replicas (max_replica_count), over the limit of %v.",
		[rc.address, n, settings.max_replica_count],
	)
}

deny contains msg if {
	some rc in deployments
	accelerator := rc.change.after.accelerator_type
	is_string(accelerator)
	not accelerator_allowed(accelerator)
	msg := sprintf(
		"%s uses %s, which is not in allowed_accelerators.",
		[rc.address, accelerator],
	)
}

deny contains msg if {
	is_number(settings.monthly_budget_usd)
	worst_case_monthly_usd > settings.monthly_budget_usd
	msg := sprintf(
		"The plan's worst-case cost is USD %v a month, over the budget of USD %v.",
		[worst_case_monthly_usd, settings.monthly_budget_usd],
	)
}

warn contains msg if {
	some rc in deployments
	some attr in ["min_replica_count", "max_replica_count"]
	sets(rc, attr)
	not is_number(planned(rc, attr))
	msg := sprintf("%s: %s isn't known until apply, so it can't be checked.", [rc.address, attr])
}

warn contains msg if {
	some rc in deployments
	window_unknown(rc)
	msg := sprintf("%s: autoscaling_policy isn't known until apply, so it can't be checked.", [rc.address])
}

warn contains msg if {
	count(settings.allowed_accelerators) > 0
	some rc in deployments
	not is_string(planned(rc, "accelerator_type"))
	msg := sprintf(
		"%s: accelerator_type isn't known until apply, so it can't be checked against allowed_accelerators.",
		[rc.address],
	)
}

warn contains msg if {
	is_number(settings.monthly_budget_usd)
	count(deployments) > 0
	count(estimates) == 0
	msg := "monthly_budget_usd is set, but the plan has no fireworks_cost_estimate result to check against it."
}

warn contains msg if {
	is_number(settings.monthly_budget_usd)
	some address in deferred_estimates
	msg := sprintf("%s isn't known until apply, so the budget check doesn't include it.", [address])
}
