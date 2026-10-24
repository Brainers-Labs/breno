package providers

import "testing"

func TestIsGeminiBase(t *testing.T) {
	for in, want := range map[string]bool{
		"https://generativelanguage.googleapis.com/v1beta/openai":  true,
		"https://GenerativeLanguage.googleapis.com/v1beta/openai/": true,
		"https://dashscope-intl.aliyuncs.com/compatible-mode/v1":   false,
		"https://api.openai.com/v1":                                false,
		"":                                                         false,
	} {
		if got := IsGeminiBase(in); got != want {
			t.Errorf("IsGeminiBase(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestGeminiReasoningEffort(t *testing.T) {
	for in, want := range map[string]string{"": "low", " LOW ": "low", "none": "none", "medium": "medium", "off": "", "OFF": ""} {
		t.Setenv("GEMINI_REASONING_EFFORT", in)
		if got := GeminiReasoningEffort(); got != want {
			t.Errorf("GEMINI_REASONING_EFFORT=%q -> %q, want %q", in, got, want)
		}
	}
}
