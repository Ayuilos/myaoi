package main

import "testing"

func TestIconsParseClean(t *testing.T) {
	for name, ic := range allIcons {
		if ic == nil {
			t.Fatalf("icon %q is nil", name)
		}
		if bad := ic.Unsupported(); len(bad) > 0 {
			t.Errorf("icon %q has unsupported SVG features: %v", name, bad)
		}
	}
	for name, art := range allOnboardingArts {
		if art == nil {
			t.Fatalf("onboarding art %q is nil", name)
		}
		if bad := art.Unsupported(); len(bad) > 0 {
			t.Errorf("onboarding art %q has unsupported SVG features: %v", name, bad)
		}
	}
	for name, ic := range allProviderIcons {
		if ic == nil {
			t.Fatalf("provider icon %q is nil", name)
		}
		if bad := ic.Unsupported(); len(bad) > 0 {
			t.Errorf("provider icon %q has unsupported SVG features: %v", name, bad)
		}
	}
}
