// Remembers the selected areas and options between launches.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// area is a box on the screen, in real pixels. The zero value means "not set".
type area struct{ X, Y, W, H int }

// usable reports whether the box is big enough and still on the screen.
func (a area) usable(screen area, minW, minH int) bool {
	return a.W > minW && a.H > minH && a.X >= screen.X && a.Y >= screen.Y &&
		a.X+a.W <= screen.X+screen.W && a.Y+a.H <= screen.Y+screen.H
}

// parseArea reads the typed X, Y, W and H. A non-empty message says what is wrong.
func parseArea(text [4]string, screen area, minW, minH int) (area, string) {
	var n [4]int
	for i, t := range text {
		v, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return area{}, "Type a number in X, Y, W and H"
		}
		n[i] = v
	}
	a := area{n[0], n[1], n[2], n[3]}
	if a.W <= minW || a.H <= minH {
		return a, fmt.Sprintf("W must be over %d and H over %d", minW, minH)
	}
	if !a.usable(screen, minW, minH) {
		return a, "That box goes off the screen"
	}
	return a, ""
}

// outline returns four strips just outside the box (top, bottom, left, right),
// so that drawing them never changes what is captured inside it.
func (a area) outline(t int) [4]area {
	return [4]area{
		{a.X - t, a.Y - t, a.W + 2*t, t},
		{a.X - t, a.Y + a.H, a.W + 2*t, t},
		{a.X - t, a.Y, t, a.H},
		{a.X + a.W, a.Y, t, a.H},
	}
}

type settings struct {
	Bar            area   `json:"bar"`
	Mark           area   `json:"mark"`
	Auto           bool   `json:"auto"`
	AnticipationMs int    `json:"anticipation_ms"`
	Tree           area   `json:"tree"` // the collecting area (the file keeps its old name)
	HitKey         string `json:"hit_key"`
	TreeLeadMs     int    `json:"tree_lead_ms"`
	Clash          area   `json:"clash"`
	ClashLeadMs    int    `json:"clash_lead_ms"`
	FishKey        int    `json:"fish_key"`    // hotkeys, as Windows key codes
	CollectKey     int    `json:"collect_key"` // 0 means the default
	ClashKey       int    `json:"clash_key"`
}

// Default hotkeys: F6, F7 and F8.
const (
	defFishKey    = 0x75
	defCollectKey = 0x76
	defClashKey   = 0x77
)

func defaultSettings() settings {
	return settings{AnticipationMs: 120, HitKey: "E", TreeLeadMs: 60, ClashLeadMs: 60,
		FishKey: defFishKey, CollectKey: defCollectKey, ClashKey: defClashKey}
}

// hotkeyName gives the name of a key that may be used as a start key: F1 to
// F12, Insert, Delete, Home, End, Page Up, Page Down, Pause, Scroll Lock and
// the number pad. Letters and digits are left out, because they would stop
// working in the game itself. It returns "" for any other key.
func hotkeyName(vk int) string {
	switch {
	case vk >= 0x70 && vk <= 0x7B:
		return "F" + strconv.Itoa(vk-0x70+1)
	case vk >= 0x60 && vk <= 0x69:
		return "Num " + strconv.Itoa(vk-0x60)
	}
	return map[int]string{0x2D: "Insert", 0x2E: "Delete", 0x24: "Home", 0x23: "End", 0x21: "Page Up",
		0x22: "Page Down", 0x13: "Pause", 0x91: "Scroll Lock", 0x6A: "Num *", 0x6B: "Num +",
		0x6D: "Num -", 0x6E: "Num .", 0x6F: "Num /"}[vk]
}

// fixHotkeys puts back the default for any start key that is missing or not
// allowed, and the defaults for all three when two of them are the same.
func (s *settings) fixHotkeys() {
	for _, k := range []struct {
		key *int
		def int
	}{{&s.FishKey, defFishKey}, {&s.CollectKey, defCollectKey}, {&s.ClashKey, defClashKey}} {
		if hotkeyName(*k.key) == "" {
			*k.key = k.def
		}
	}
	if s.FishKey == s.CollectKey || s.FishKey == s.ClashKey || s.CollectKey == s.ClashKey {
		s.FishKey, s.CollectKey, s.ClashKey = defFishKey, defCollectKey, defClashKey
	}
}

// loadSettings falls back to the defaults if the file is missing or damaged.
func loadSettings(path string) settings {
	s := defaultSettings()
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &s) != nil {
		return defaultSettings()
	}
	if s.AnticipationMs < 0 || s.AnticipationMs > 400 {
		s.AnticipationMs = defaultSettings().AnticipationMs
	}
	if s.TreeLeadMs < 0 || s.TreeLeadMs > 300 {
		s.TreeLeadMs = defaultSettings().TreeLeadMs
	}
	if s.ClashLeadMs < 0 || s.ClashLeadMs > 300 {
		s.ClashLeadMs = defaultSettings().ClashLeadMs
	}
	s.fixHotkeys()
	return s
}

func saveSettings(path string, s settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	// Write beside the file first, so a crash cannot leave half a file.
	if err := os.WriteFile(path+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
