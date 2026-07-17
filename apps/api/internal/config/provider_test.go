package config

import "testing"

// Each provider's endpoint and model must travel with its key: dropping in one
// API key has to be enough. Picking the wrong pair would send a key to another
// vendor's endpoint.
func TestResolveAIProviderPicksMatchingEndpoint(t *testing.T) {
	tests := []struct {
		name      string
		env       map[string]string
		wantKey   string
		wantBase  string
		wantModel string
	}{
		{
			name:      "gemini key selects the gemini endpoint",
			env:       map[string]string{"GEMINI_API_KEY": "g-key"},
			wantKey:   "g-key",
			wantBase:  "https://generativelanguage.googleapis.com/v1beta/openai",
			wantModel: "gemini-flash-latest",
		},
		{
			name:      "qwen key selects the dashscope endpoint",
			env:       map[string]string{"QWEN_API_KEY": "q-key"},
			wantKey:   "q-key",
			wantBase:  "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
			wantModel: "qwen-plus",
		},
		{
			name:      "glm key selects the glm endpoint",
			env:       map[string]string{"GLM_API_KEY": "z-key"},
			wantKey:   "z-key",
			wantBase:  "https://open.bigmodel.cn/api/paas/v4",
			wantModel: "glm-4",
		},
		{
			name:      "gemini wins when several keys are present",
			env:       map[string]string{"GEMINI_API_KEY": "g-key", "QWEN_API_KEY": "q-key", "GLM_API_KEY": "z-key"},
			wantKey:   "g-key",
			wantBase:  "https://generativelanguage.googleapis.com/v1beta/openai",
			wantModel: "gemini-flash-latest",
		},
		{
			name:      "explicit overrides win over the provider default",
			env:       map[string]string{"GEMINI_API_KEY": "g-key", "GEMINI_MODEL_NAME": "gemini-2.5-pro", "GEMINI_API_BASE": "https://proxy.internal/v1"},
			wantKey:   "g-key",
			wantBase:  "https://proxy.internal/v1",
			wantModel: "gemini-2.5-pro",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			key, base, model := resolveAIProvider()
			if key != tc.wantKey {
				t.Errorf("key = %q, want %q", key, tc.wantKey)
			}
			if base != tc.wantBase {
				t.Errorf("base = %q, want %q", base, tc.wantBase)
			}
			if model != tc.wantModel {
				t.Errorf("model = %q, want %q", model, tc.wantModel)
			}
		})
	}
}

// With no key configured the app still boots (development); it simply has no
// credential.
func TestResolveAIProviderWithNoKey(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("QWEN_API_KEY", "")
	t.Setenv("GLM_API_KEY", "")

	key, base, model := resolveAIProvider()
	if key != "" {
		t.Errorf("key = %q, want empty", key)
	}
	if base == "" || model == "" {
		t.Error("base and model must still carry defaults so development boots")
	}
}
