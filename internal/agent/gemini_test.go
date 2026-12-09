package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestGeminiEndpointEscapesModel asserts that path-segment-special characters
// in the model are escaped by geminiEndpoint (defense in depth).
func TestGeminiEndpointEscapesModel(t *testing.T) {
	const prefix = "https://generativelanguage.googleapis.com/v1beta/models/"
	const suffix = ":generateContent"
	cases := []struct {
		model string
		want  string
	}{
		{"/evil", "%2Fevil"},
		{"?x=1", "%3Fx=1"},
		{"#frag", "%23frag"},
		{"/a?b#c", "%2Fa%3Fb%23c"},
		{"gemini-4-hydrogen", "gemini-4-hydrogen"},
		{"a b", "a%20b"},
	}
	for _, tc := range cases {
		got := geminiEndpoint(tc.model)
		want := prefix + tc.want + suffix
		if got != want {
			t.Errorf("geminiEndpoint(%q) = %q, want %q", tc.model, got, want)
		}
		if !strings.HasPrefix(got, prefix) || !strings.HasSuffix(got, suffix) {
			t.Errorf("geminiEndpoint(%q) = %q, expected %s...%s", tc.model, got, prefix, suffix)
		}
	}
}

// TestGeminiRequestSystemInstructionSeparation asserts that system and user
// text are not concatenated for Gemini: system goes through systemInstruction
// and contents carries only the user text.
func TestGeminiRequestSystemInstructionSeparation(t *testing.T) {
	req := geminiRequest{
		Contents: []geminiContent{
			{Parts: []geminiPart{{Text: "user prompt"}}},
		},
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: "system instruction"}},
		},
		GenConfig: &geminiGenConfig{Temperature: 0.2},
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	sys, _ := body["systemInstruction"].(map[string]any)
	sysParts, _ := sys["parts"].([]any)
	sysText, _ := sysParts[0].(map[string]any)["text"].(string)
	if sysText != "system instruction" {
		t.Fatalf("expected systemInstruction.parts[0].text == system, got %q", sysText)
	}
	contents, _ := body["contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("expected 1 content, got %d", len(contents))
	}
	parts, _ := contents[0].(map[string]any)["parts"].([]any)
	userText, _ := parts[0].(map[string]any)["text"].(string)
	if userText != "user prompt" {
		t.Fatalf("expected contents[0].parts[0].text == user, got %q", userText)
	}
	if strings.Contains(userText, "system instruction") {
		t.Fatal("user text must not contain the system prefix")
	}
	if _, ok := body["generationConfig"]; !ok {
		t.Error("expected generationConfig to be present")
	}
}
