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
}
