package theme

import "testing"

func TestOneDarkProUsesClassicBlueAccent(t *testing.T) {
	th, ok := Lookup("one-dark-pro")
	if !ok || th.Accent != "#61afef" {
		t.Fatalf("One Dark Pro accent = %+v", th)
	}
	if th.Appearance != "dark" || Default != "dark" {
		t.Fatalf("default theme/appearance = %+v/%s", th, Default)
	}
}

func TestNormalizeFallsBackToDefault(t *testing.T) {
	for _, id := range []string{"", "dark-catppuccin", "light-nord", "nonsense", "SYSTEM"} {
		if got := Normalize(id); got != Default {
			t.Fatalf("Normalize(%q) = %q, want %q", id, got, Default)
		}
	}
	if Normalize("nord") != "nord" || !Valid("system") || !Valid("dark") {
		t.Fatal("valid theme rejected")
	}
}

func TestFixedThemesIgnoreSystemAppearance(t *testing.T) {
	for _, th := range Themes {
		if !IsDark(th.ID, false) || !IsDark(th.ID, true) {
			t.Fatalf("%s should stay dark", th.ID)
		}
	}
	if !IsDark("system", true) || IsDark("system", false) || !IsDark("dark", false) || IsDark("light", true) {
		t.Fatal("system/light/dark appearance resolution failed")
	}
}

func TestExtraThemesAndOpaqueGlass(t *testing.T) {
	if len(Extra) < 10 {
		t.Fatalf("extra themes = %d, want at least 10", len(Extra))
	}
	seen := map[string]bool{}
	for _, th := range append(append([]Theme{}, Themes...), Extra...) {
		if seen[th.ID] {
			t.Fatalf("duplicate theme id %q", th.ID)
		}
		seen[th.ID] = true
		if got, ok := Lookup(th.ID); !ok || got.ID != th.ID {
			t.Fatalf("Lookup(%q) failed", th.ID)
		}
		if !Valid(th.ID) || Normalize(th.ID) != th.ID {
			t.Fatalf("theme %q should be valid", th.ID)
		}
	}
	glass, ok := Lookup("opaque-glass")
	if !ok || !glass.Opaque || glass.Appearance != "dark" {
		t.Fatalf("opaque glass theme missing: %+v", glass)
	}
	light, ok := Lookup("opaque-glass-light")
	if !ok || !light.Opaque || light.Appearance != "light" {
		t.Fatalf("opaque glass light theme missing: %+v", light)
	}
}

func TestAccentValidationAndNormalization(t *testing.T) {
	for _, good := range []string{"", "#5E8BFF", "#abcdef", "#123456"} {
		if !ValidAccent(good) {
			t.Fatalf("valid accent rejected: %q", good)
		}
	}
	for _, bad := range []string{"5E8BFF", "#12345", "#GGGGGG", "#1234567", "red"} {
		if ValidAccent(bad) {
			t.Fatalf("invalid accent accepted: %q", bad)
		}
	}
	if got := NormalizeAccent("#abcdef"); got != "#ABCDEF" {
		t.Fatalf("normalize = %q", got)
	}
	if got := NormalizeAccent("invalid"); got != "" {
		t.Fatal("invalid accent should normalize to empty")
	}
	if len(AccentPresets) < 6 {
		t.Fatal("expected accent presets")
	}
}
