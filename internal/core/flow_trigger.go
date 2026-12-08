package core

import "strings"

func matchAppPattern(pattern, value string) bool {
	pattern = strings.TrimSpace(pattern)
	value = strings.TrimSpace(value)
	if pattern == "" || value == "" {
		return false
	}
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		if prefix == "" {
			return false
		}
		return len(value) >= len(prefix) && strings.EqualFold(value[:len(prefix)], prefix)
	}
	return strings.EqualFold(pattern, value)
}

func triggerMatchesSource(tr *FlowTrigger, source SourceContext) bool {
	if tr == nil {
		return false
	}
	for _, pat := range tr.AppIDs {
		if matchAppPattern(pat, source.AppID) {
			return true
		}
	}
	for _, pat := range tr.AppNames {
		if matchAppPattern(pat, source.AppName) {
			return true
		}
	}
	return false
}

// MatchFlowsForSource returns enabled flows whose FlowTrigger matches source
// and whose input kind accepts input (empty input accepts all kinds). Custom
// flows are ordered ahead of built-in flows, preserving relative order.
func MatchFlowsForSource(flows []Flow, source SourceContext, input MediaKind) []Flow {
	if strings.TrimSpace(source.AppID) == "" && strings.TrimSpace(source.AppName) == "" {
		return nil
	}
	var custom, builtin []Flow
	for _, f := range flows {
		if !f.Enabled || !triggerMatchesSource(f.Trigger, source) {
			continue
		}
		if input != "" && f.Input != MediaAny && f.Input != input {
			continue
		}
		if f.Builtin {
			builtin = append(builtin, copyFlow(f))
		} else {
			custom = append(custom, copyFlow(f))
		}
	}
	if len(custom) == 0 && len(builtin) == 0 {
		return nil
	}
	out := make([]Flow, 0, len(custom)+len(builtin))
	out = append(out, custom...)
	out = append(out, builtin...)
	return out
}
