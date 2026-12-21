package provider

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/amrutp24/terraform-provider-fireworks/internal/client"
)

// The real API only accepts protobuf durations in seconds, e.g. "600s".
var mockProtoDuration = regexp.MustCompile(`^\d+s$`)

func mockSeconds(field, v string) (int64, string) {
	if !mockProtoDuration.MatchString(v) {
		return 0, fmt.Sprintf("proto: invalid google.protobuf.Duration value %q (%s)", v, field)
	}
	n, _ := strconv.ParseInt(strings.TrimSuffix(v, "s"), 10, 64)
	return n, ""
}

// applyMockAutoscaling mimics the real API (verified 2026-12-21): it rejects
// out-of-range values with the API's messages and fills in defaults. The docs
// don't say whether a policy sent on update replaces the stored one or is
// merged into it, so the mock does either: replace by default, merge when
// merge is set. An update without a policy keeps the existing one.
func applyMockAutoscaling(dep *client.Deployment, existing *client.AutoscalingPolicy, merge bool) string {
	p := dep.AutoscalingPolicy
	if p == nil {
		if existing != nil {
			dep.AutoscalingPolicy = existing
			return ""
		}
		p = &client.AutoscalingPolicy{}
	}
	if merge && existing != nil {
		if p.ScaleUpWindow == "" {
			p.ScaleUpWindow = existing.ScaleUpWindow
		}
		if p.ScaleDownWindow == "" {
			p.ScaleDownWindow = existing.ScaleDownWindow
		}
		if p.ScaleToZeroWindow == "" {
			p.ScaleToZeroWindow = existing.ScaleToZeroWindow
		}
		if p.LoadTargets == nil {
			p.LoadTargets = existing.LoadTargets
		}
		// Only an explicit (possibly empty) map changes the schedules.
		if p.ScalingSchedules == nil {
			p.ScalingSchedules = existing.ScalingSchedules
		}
	}

	if p.ScaleUpWindow == "" {
		p.ScaleUpWindow = "30s"
	}
	if p.ScaleDownWindow == "" {
		p.ScaleDownWindow = "600s"
	}
	if p.ScaleToZeroWindow == "" {
		p.ScaleToZeroWindow = "3600s"
	}
	for field, v := range map[string]string{"scale_up_window": p.ScaleUpWindow, "scale_down_window": p.ScaleDownWindow} {
		secs, msg := mockSeconds(field, v)
		if msg != "" {
			return msg
		}
		if secs > 3600 {
			return fmt.Sprintf("autoscaling_policy.%s: value must be greater than or equal to 0s and less than or equal to 3600s", field)
		}
	}
	secs, msg := mockSeconds("scale_to_zero_window", p.ScaleToZeroWindow)
	if msg != "" {
		return msg
	}
	if secs < 300 {
		return "autoscaling_policy.scale_to_zero_window: scale_to_zero_window must be at least 5 minutes"
	}

	if p.LoadTargets == nil {
		p.LoadTargets = map[string]float64{}
	}
	if _, ok := p.LoadTargets[client.DefaultLoadTarget]; !ok {
		p.LoadTargets[client.DefaultLoadTarget] = 0.8
	}
	if v := p.LoadTargets[client.DefaultLoadTarget]; v < 0.3 || v > 0.9 {
		return fmt.Sprintf("invalid deployment: default load target value %f must be between 0.3 and 0.9", v)
	}

	schedules := map[string]client.ScalingSchedule{}
	if p.ScalingSchedules != nil {
		schedules = *p.ScalingSchedules
	}
	for name, s := range schedules {
		secs, msg := mockSeconds("scaling_schedules.duration", s.Duration)
		if msg != "" {
			return msg
		}
		if secs < 300 || secs > 604800 {
			return fmt.Sprintf("autoscaling_policy.scaling_schedules[%q].duration: value must be greater than or equal to 300s and less than or equal to 604800s", name)
		}
	}
	p.ScalingSchedules = &schedules
	dep.AutoscalingPolicy = p
	return ""
}
