package agent

import (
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
