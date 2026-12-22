package fireworks.guardrails_test

import data.fireworks.guardrails

# A plan with one deployment. after is what the plan knows about it; set
# lists the attributes its configuration sets. Terraform leaves a value out
# of after when it isn't known until apply.
plan(after, set) := {
	"resource_changes": [{
		"address": "fireworks_deployment.x",
		"type": "fireworks_deployment",
		"mode": "managed",
		"change": {"actions": ["create"], "after": after, "after_unknown": {}},
	}],
	"configuration": {"root_module": {"resources": [{
		"address": "fireworks_deployment.x",
		"type": "fireworks_deployment",
		"mode": "managed",
		"expressions": {attr: {} | some attr in set},
	}]}},
}

estimate(name, usd) := {
	"address": sprintf("data.fireworks_cost_estimate.%s", [name]),
	"type": "fireworks_cost_estimate",
	"mode": "data",
	"values": {"max_monthly_usd": usd},
}

test_defaults_pass if {
	count(guardrails.deny) == 0 with input as plan({}, [])
	count(guardrails.warn) == 0 with input as plan({}, [])
}

test_always_on_denied if {
	msgs := guardrails.deny with input as plan({"min_replica_count": 1}, ["min_replica_count"])
	count(msgs) == 1
	some msg in msgs
	contains(msg, "fireworks_deployment.x keeps replicas running when idle")
}

test_always_on_allowed if {
	count(guardrails.deny) == 0 with input as plan({"min_replica_count": 1}, ["min_replica_count"])
		with data.fireworks_guardrails as {"allow_always_on": ["fireworks_deployment.x"]}
}

# With no max_replica_count, Fireworks uses the minimum.
test_max_defaults_to_min if {
	msgs := guardrails.deny with input as plan({"min_replica_count": 6}, ["min_replica_count"])
		with data.fireworks_guardrails as {"allow_always_on": ["fireworks_deployment.x"]}
	msgs == {"fireworks_deployment.x can scale to 6 replicas (max_replica_count), over the limit of 4."}
}

test_window_over_limit if {
	after := {"autoscaling_policy": {"scale_to_zero_window": "7200s"}}
	msgs := guardrails.deny with input as plan(after, ["autoscaling_policy"])
	msgs == {"fireworks_deployment.x waits 7200s before scaling to zero (scale_to_zero_window), over the limit of 1h."}
}

test_window_at_limit if {
	after := {"autoscaling_policy": {"scale_to_zero_window": "3600s"}}
	count(guardrails.deny) == 0 with input as plan(after, ["autoscaling_policy"])
}

# Set in configuration but missing from the plan: not known until apply.
test_unknown_count_warns if {
	p := plan({}, ["min_replica_count"])
	count(guardrails.deny) == 0 with input as p
	msgs := guardrails.warn with input as p
	msgs == {"fireworks_deployment.x: min_replica_count isn't known until apply, so it can't be checked."}
}

# An unknown minimum doesn't hide a long idle window.
test_unknown_min_still_checks_window if {
	after := {"autoscaling_policy": {"scale_to_zero_window": "6h"}}
	p := plan(after, ["min_replica_count", "autoscaling_policy"])
	denied := guardrails.deny with input as p
	denied == {"fireworks_deployment.x waits 6h before scaling to zero (scale_to_zero_window), over the limit of 1h."}
	count(guardrails.warn) == 1 with input as p
}

# An always-on deployment never scales to zero, so its window isn't reported.
test_always_on_window_not_reported if {
	after := {"min_replica_count": 1, "autoscaling_policy": {"scale_to_zero_window": "6h"}}
	msgs := guardrails.deny with input as plan(after, ["min_replica_count", "autoscaling_policy"])
	count(msgs) == 1
	some msg in msgs
	contains(msg, "keeps replicas running when idle")
}

test_deleted_deployment_ignored if {
	p := json.patch(plan({"min_replica_count": 1}, ["min_replica_count"]), [
		{"op": "replace", "path": "/resource_changes/0/change/actions", "value": ["delete"]},
		{"op": "replace", "path": "/resource_changes/0/change/after", "value": null},
	])
	count(guardrails.deny) == 0 with input as p
	count(guardrails.warn) == 0 with input as p
}

test_budget_sums_estimates if {
	p := object.union(plan({}, []), {"prior_state": {"values": {"root_module": {
		"resources": [estimate("a", 6000)],
		"child_modules": [{"resources": [estimate("b", 5000)]}],
	}}}})
	over := guardrails.deny with input as p with data.fireworks_guardrails as {"monthly_budget_usd": 10000}
	over == {"The plan's worst-case cost is USD 11000 a month, over the budget of USD 10000."}
	count(guardrails.deny) == 0 with input as p with data.fireworks_guardrails as {"monthly_budget_usd": 11000}
	count(guardrails.deny) == 0 with input as p
}

test_partial_settings_keep_defaults if {
	s := guardrails.settings with data.fireworks_guardrails as {"max_replica_count": 10}
	s.max_replica_count == 10
	s.max_scale_to_zero_window == "1h"
	s.allow_always_on == []
}
