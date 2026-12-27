package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "AutoFisher", "settings.json")
	if got := loadSettings(path); got != defaultSettings() {
		t.Fatalf("no file: %+v", got)
	}
	want := settings{Bar: area{-1500, 900, 870, 40}, Mark: area{700, 300, 400, 300}, Auto: true, AnticipationMs: 180,
		Tree: area{480, 530, 322, 24}, HitKey: "Space", TreeLeadMs: 90,
		Clash: area{570, 392, 140, 140}, ClashLeadMs: 75, FishKey: 0x74, CollectKey: 0x2D, ClashKey: 0x61}
	for i := 0; i < 2; i++ { // the second save must replace the first
		if err := saveSettings(path, want); err != nil {
			t.Fatal(err)
		}
	}
	if got := loadSettings(path); got != want {
		t.Fatalf("round trip: %+v", got)
	}
	for _, bad := range []string{"", "not json", `{"bar":{"X":1`, `{"anticipation_ms":"x"}`} {
		os.WriteFile(path, []byte(bad), 0o644)
		if got := loadSettings(path); got != defaultSettings() {
			t.Errorf("damaged file %q: %+v", bad, got)
		}
	}
	screen := area{-1920, 0, 3840, 1080}
	for _, c := range []struct {
		a    area
		want bool
	}{
		{want.Bar, true}, {area{}, false}, {area{1500, 900, 870, 40}, false},
		{area{0, 1060, 870, 40}, false}, {area{0, 0, 30, 40}, false},
	} {
		if c.a.usable(screen, 40, 10) != c.want {
			t.Errorf("usable(%+v) != %v", c.a, c.want)
		}
	}
}

func TestTypedArea(t *testing.T) {
	screen := area{-1920, 0, 3840, 1080}
	for _, c := range []struct {
		in [4]string
		ok bool
	}{
		{[4]string{"100", "900", "870", "40"}, true},
		{[4]string{" -1500", "5", "300 ", "40"}, true},
		{[4]string{"", "900", "870", "40"}, false},
		{[4]string{"-", "900", "870", "40"}, false},
		{[4]string{"1a", "900", "870", "40"}, false},
		{[4]string{"100", "900", "8", "40"}, false},
		{[4]string{"100", "900", "-870", "40"}, false},
		{[4]string{"1900", "900", "870", "40"}, false},
		{[4]string{"999999", "999999", "999999", "999999"}, false},
	} {
		a, problem := parseArea(c.in, screen, 40, 10)
		if (problem == "") != c.ok {
			t.Errorf("%q: %+v %q", c.in, a, problem)
		}
	}
}

func TestOutlineStaysOutside(t *testing.T) {
	a := area{100, 200, 300, 50}
	for _, s := range a.outline(3) {
		if s.X < a.X+a.W && s.X+s.W > a.X && s.Y < a.Y+a.H && s.Y+s.H > a.Y {
			t.Errorf("strip %+v covers part of the captured box", s)
		}
		if s.W <= 0 || s.H <= 0 {
			t.Errorf("empty strip %+v", s)
		}
	}
}

// Settings saved by the fishing-only version must still load, with the tree
// options at their defaults.
func TestOldSettingsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := `{"bar":{"X":100,"Y":900,"W":870,"H":40},"mark":{"X":700,"Y":300,"W":400,"H":300},"auto":true,"anticipation_ms":140}`
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	got := loadSettings(path)
	if got.Bar.W != 870 || !got.Auto || got.AnticipationMs != 140 {
		t.Fatalf("old values lost: %+v", got)
	}
	if got.HitKey != "E" || got.TreeLeadMs != 60 || got.Tree != (area{}) {
		t.Fatalf("tree defaults wrong: %+v", got)
	}
	if got.Clash != (area{}) || got.ClashLeadMs != 60 || got.FishKey != 0x75 || got.CollectKey != 0x76 || got.ClashKey != 0x77 {
		t.Fatalf("clash and hotkey defaults wrong: %+v", got)
	}
}

// The version before this one saved tree_mode; it is ignored now, and the
// old collecting area is still used.
func TestSettingsFromTreeVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := `{"tree":{"X":480,"Y":530,"W":322,"H":24},"tree_mode":true,"hit_key":"F","tree_lead_ms":80}`
	os.WriteFile(path, []byte(old), 0o644)
	got := loadSettings(path)
	if got.Tree != (area{480, 530, 322, 24}) || got.HitKey != "F" || got.TreeLeadMs != 80 || got.FishKey != 0x75 {
		t.Fatalf("%+v", got)
	}
}

func TestHotkeys(t *testing.T) {
	for vk, name := range map[int]string{0x70: "F1", 0x7B: "F12", 0x75: "F6", 0x2D: "Insert", 0x60: "Num 0", 0x69: "Num 9", 0x91: "Scroll Lock"} {
		if got := hotkeyName(vk); got != name {
			t.Errorf("hotkeyName(%#x) = %q, want %q", vk, got, name)
		}
	}
	for _, vk := range []int{0, 0x1B, 0x20, 0x41, 0x5A, 0x30, 0x39, 0x0D, 0x7C, 0x11, 0x01, 0x02, 0x7C, 0x5F} {
		if hotkeyName(vk) != "" {
			t.Errorf("key %#x should not be allowed", vk)
		}
	}
	for _, c := range []struct {
		in, want [3]int
	}{
		{[3]int{0, 0, 0}, [3]int{0x75, 0x76, 0x77}},
		{[3]int{0x70, 0x71, 0x72}, [3]int{0x70, 0x71, 0x72}},
		{[3]int{0x41, 0x76, 0x77}, [3]int{0x75, 0x76, 0x77}}, // a letter: back to the default
		{[3]int{0x70, 0x70, 0x72}, [3]int{0x75, 0x76, 0x77}}, // two the same: all back
		{[3]int{0x76, 0x76, 0x77}, [3]int{0x75, 0x76, 0x77}},
		{[3]int{0x7B, 0x2E, 0x6A}, [3]int{0x7B, 0x2E, 0x6A}},
	} {
		s := settings{FishKey: c.in[0], CollectKey: c.in[1], ClashKey: c.in[2]}
		s.fixHotkeys()
		if got := [3]int{s.FishKey, s.CollectKey, s.ClashKey}; got != c.want {
			t.Errorf("%v -> %v, want %v", c.in, got, c.want)
		}
	}
}
