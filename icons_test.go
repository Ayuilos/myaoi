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
	for name, ic := range allProviderIcons {
		if ic == nil {
			t.Fatalf("provider icon %q is nil", name)
		}
		if bad := ic.Unsupported(); len(bad) > 0 {
			t.Errorf("provider icon %q has unsupported SVG features: %v", name, bad)
		}
	}
}

func TestProviderIconsCoverage(t *testing.T) {
	for _, k := range []string{kindChatGPT, kindOpenAI, kindAnthropic, kindGemini, kindDeepseek, kindQwen, kindOpenRouter, kindWorkbuddy, kindMagpie, kindOllama, kindLMStudio} {
		if ic := providerIcon(k, ""); ic == nil || ic == brandIconGeneric {
			t.Errorf("kind %q has no brand icon", k)
		}
	}
	for _, id := range []string{"groq", "mistral", "xai", "moonshotai", "zhipuai", "siliconflow", "togetherai", "fireworks", "fireworks-ai", "perplexity", "cohere", "ollama", "lmstudio", "lm-studio"} {
		if ic := providerIcon(kindCustom, id); ic == nil || ic == brandIconGeneric {
			t.Errorf("catalog id %q has no brand icon", id)
		}
	}
}
