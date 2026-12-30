package provider

import "testing"

// The slim Add catalog offers no Remote magpie entry, while the runtime
// preset table keeps it for a provider already saved from that preset.
func TestAddCatalogOffersNoRemoteMagpie(t *testing.T) {
	runtimeRemote := false
	for _, p := range Presets() {
		if p.ID == RemoteMagpiePreset {
			runtimeRemote = true
		}
	}
	if !runtimeRemote {
		t.Fatal("runtime preset table lost Remote magpie")
	}
	for _, p := range AddCatalog() {
		if p.ID == RemoteMagpiePreset || p.Kind == KindRemote {
			t.Fatalf("Add catalog offers Remote magpie: %+v", p)
		}
	}
}
