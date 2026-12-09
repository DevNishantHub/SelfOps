package main

import "testing"

func TestEnvInt(t *testing.T) {
	t.Setenv("GEMINI_RPM", "7")
	if got := envInt("GEMINI_RPM", 10); got != 7 {
		t.Fatalf("got %d", got)
	}
	for _, bad := range []string{"", "abc", "0", "-3"} {
		t.Setenv("GEMINI_RPM", bad)
		if got := envInt("GEMINI_RPM", 10); got != 10 {
			t.Fatalf("%q -> %d, want fallback", bad, got)
		}
	}
}
