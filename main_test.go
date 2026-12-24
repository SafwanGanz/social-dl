package main

import "testing"

func TestIsYouTubeBotCheckError(t *testing.T) {
	tests := []struct {
		output string
		want   bool
	}{
		{output: "ERROR: [youtube] id: Sign in to )", want: true},
		{output: "Sign in to confirm you're not a bot", want: true},
		{output: "video unavailable", want: false},
	}

	for _, tt := range tests {
		if got := isYouTubeBotCheckError(tt.output); got != tt.want {
			t.Errorf("isYouTubeBotCheckError(%q) = %t, want %t", tt.output, got, tt.want)
		}
	}
}
