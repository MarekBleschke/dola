package main

import "testing"

func TestTakesOnlyAPortThatIsNotTheLiveApps(t *testing.T) {
	if url, err := target([]string{"18581"}); err != nil || url != "http://127.0.0.1:18581" {
		t.Errorf("target(18581) = %q, %v", url, err)
	}
	for _, args := range [][]string{nil, {"8581"}, {"08581"}, {"0"}, {"99999"}, {"mera.example.ts.net"}, {"18581", "more"}} {
		if url, err := target(args); err == nil {
			t.Errorf("target(%q) = %q, want an error", args, url)
		}
	}
}
