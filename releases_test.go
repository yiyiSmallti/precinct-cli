package main

import "testing"

func TestEmbeddedReleases(t *testing.T) {
	providers, err := decodeJSON[map[string]provider](providersJSON)
	if err != nil {
		t.Fatalf("decode providers.json: %v", err)
	}
	releases, err := loadReleases(providers)
	if err != nil {
		t.Fatalf("load releases.json: %v", err)
	}

	// Match the six packages built by build.sh.
	want := []string{"github", "gitlab", "feishu", "wecom", "tmeet", "dingtalk"}
	if len(releases) != len(want) {
		t.Errorf("got %d release pins, want %d", len(releases), len(want))
	}
	for _, id := range want {
		if _, ok := releases[id]; !ok {
			t.Errorf("missing release pin for %s", id)
		}
	}
}
