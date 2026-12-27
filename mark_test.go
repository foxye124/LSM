package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func whole(t *testing.T, path string) Frame {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var img image.Image
	if img, err = png.Decode(f); err != nil {
		t.Fatal(err)
	}
	return crop(img, img.Bounds())
}

func TestMark(t *testing.T) {
	files, _ := filepath.Glob("/tmp/claude-0/-home-claude/488d8440-34b9-5611-ba89-663ca924185d/scratchpad/variants/*.png")
	others, _ := filepath.Glob("/mnt/user-data/uploads/*.png")
	for _, p := range append(files, others...) {
		want := strings.HasPrefix(filepath.Base(p), "pos_")
		if got := HasMark(whole(t, p)); got != want {
			t.Errorf("%s: got %v, want %v", filepath.Base(p), got, want)
		}
	}
	t.Logf("checked %d pictures with a mark or variants, %d minigame screenshots", len(files), len(others))
}

// Runs the cycle with scripted screen contents and records each click.
func TestCycle(t *testing.T) {
	var clicks []float64
	f := NewFisher()
	for i := 0; i < 14000; i++ { // 140 s in 10 ms steps
		now := float64(i) / 100
		mark := now >= 8 && now < 9.5
		bar := (now >= 9 && now < 15) && !(now >= 11 && now < 11.5) // brief dropout
		if f.Step(now, bar, mark) {
			clicks = append(clicks, now)
		}
	}
	// cast, hook, recast after the catch, then a click every 20 s without a bite
	want := []float64{1.5, 8.01, 19, 39, 59, 79, 99, 119, 139}
	t.Log(clicks)
	if len(clicks) != len(want) {
		t.Fatalf("clicks %v, want about %v", clicks, want)
	}
	for i := range want {
		if d := clicks[i] - want[i]; d < -0.1 || d > 0.1 {
			t.Errorf("click %d at %.2f, want about %.2f", i, clicks[i], want[i])
		}
	}
}

// Something that always looks like a mark must never count as a bite: the only
// clicks are the cast and the 20 s retries.
func TestStaticMarkIgnored(t *testing.T) {
	f := NewFisher()
	var clicks []float64
	for i := 0; i < 5000; i++ {
		if f.Step(float64(i)/100, false, true) {
			clicks = append(clicks, float64(i)/100)
		}
	}
	if len(clicks) != 3 || clicks[1] < 21 || clicks[2] < 41 {
		t.Fatalf("clicks %v", clicks)
	}
}

// A bite with no minigame afterwards must lead back to casting.
func TestMissedHook(t *testing.T) {
	var clicks []float64
	f := NewFisher()
	for i := 0; i < 1500; i++ {
		now := float64(i) / 100
		if f.Step(now, false, now >= 5 && now < 6) {
			clicks = append(clicks, now)
		}
	}
	t.Log(clicks) // cast, hook, cast again
	if len(clicks) != 3 {
		t.Fatalf("clicks %v", clicks)
	}
}

// Things that are orange but are not the mark.
func TestMarkLookalikes(t *testing.T) {
	draw := func(rects ...[4]int) Frame {
		f := Frame{W: 200, H: 200, Pix: make([]byte, 200*200*4)}
		for i := 0; i < len(f.Pix); i += 4 {
			f.Pix[i], f.Pix[i+1], f.Pix[i+2] = 28, 16, 20 // dark background
		}
		for _, r := range rects {
			for y := r[1]; y < r[1]+r[3]; y++ {
				for x := r[0]; x < r[0]+r[2]; x++ {
					i := (y*200 + x) * 4
					f.Pix[i], f.Pix[i+1], f.Pix[i+2] = 10, 170, 240
				}
			}
		}
		return f
	}
	if !HasMark(draw([4]int{90, 50, 12, 21}, [4]int{90, 74, 12, 11})) {
		t.Error("plain mark missed")
	}
	for name, f := range map[string]Frame{
		"stem only":  draw([4]int{90, 50, 12, 21}),
		"long bar":   draw([4]int{20, 50, 150, 12}),
		"two bars":   draw([4]int{90, 50, 12, 21}, [4]int{90, 74, 12, 21}),
		"dot aside":  draw([4]int{90, 50, 12, 21}, [4]int{115, 74, 12, 11}),
		"dot far":    draw([4]int{90, 50, 12, 21}, [4]int{90, 100, 12, 11}),
		"two blocks": draw([4]int{90, 50, 30, 30}, [4]int{90, 85, 30, 30}),
	} {
		if HasMark(f) {
			t.Error("clicked on", name)
		}
	}
}

// A toy rod: a click casts or reels in, a bite comes 10 s after casting. The
// first fish snaps at once and the bot's clicking casts the rod by accident, so
// the bot's next cast reels it back in. It has to recover by itself.
func TestInstantSnap(t *testing.T) {
	for _, flash := range []float64{0, 0.02, 0.3, 1} { // how long the bar shows
		f := NewFisher()
		lineOut, biteAt, barUntil, games := false, 0.0, -1.0, 0
		var times []float64
		for i := 0; i < 8000; i++ {
			now := float64(i) / 100
			bar := now < barUntil
			mark := lineOut && now >= biteAt && now < biteAt+1.5
			if !f.Step(now, bar, mark) {
				continue
			}
			switch {
			case mark: // hooked
				games++
				times = append(times, now)
				lineOut = false
				barUntil = now + 6
				if games == 1 {
					barUntil = now + flash
					lineOut, biteAt = true, now+flash+10 // accidental cast
				}
			case lineOut:
				lineOut = false
			default:
				lineOut, biteAt = true, now+10
			}
		}
		if games < 2 || times[1]-times[0] > 40 {
			t.Errorf("bar shown %.2f s: did not recover, games at %v", flash, times)
		} else {
			t.Logf("bar shown %.2f s: next fish hooked %.0f s after the snap", flash, times[1]-times[0])
		}
	}
}
