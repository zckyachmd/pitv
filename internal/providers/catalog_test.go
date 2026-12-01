package providers

import "testing"

func TestCatalogLookupAndStableIDs(t *testing.T) {
	ids := IDs()
	if len(ids) != 14 {
		t.Fatalf("provider count = %d, want 14", len(ids))
	}
	for i, id := range ids {
		if i > 0 && ids[i-1] >= id {
			t.Fatalf("provider IDs are not strictly sorted: %q then %q", ids[i-1], id)
		}
		if _, ok := Lookup(id); !ok {
			t.Errorf("Lookup(%q) did not find listed provider", id)
		}
	}
	if _, ok := Lookup("https://example.com"); ok {
		t.Fatal("URL-shaped provider ID was accepted")
	}
	if _, ok := Lookup("unknown"); ok {
		t.Fatal("unknown provider ID was accepted")
	}
}

func TestCatalogPolicies(t *testing.T) {
	if got, ok := Lookup("youtube"); !ok || got.URL != "https://www.youtube.com/tv" || got.UA == "" || !got.H264 || got.Input != "dpad" {
		t.Fatalf("YouTube policy = %+v, found=%v", got, ok)
	}
	if got, ok := Lookup("jellyfin"); !ok || got.URL != "" || !got.H264 || got.Input != "dpad" {
		t.Fatalf("Jellyfin policy = %+v, found=%v", got, ok)
	}
}
