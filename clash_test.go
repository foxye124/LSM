package main

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"sync"
	"testing"
)

const clashDir = "/tmp/claude-0/-home-claude/488d8440-34b9-5611-ba89-663ca924185d/scratchpad/full2"

func clashFrame(t testing.TB, i int) image.Image {
	f, err := os.Open(fmt.Sprintf("%s/f_%03d.png", clashDir, i+1))
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// The recording is 1280x720 and the dial's middle is about (640, 462.7).
var clashBoxes = map[string]image.Rectangle{
	"tight":  image.Rect(566, 389, 714, 537),
	"loose":  image.Rect(520, 350, 760, 580),
	"offset": image.Rect(500, 380, 800, 560),
	"screen": image.Rect(0, 0, 1280, 720),
}

var (
	clashMu    sync.Mutex
	clashCache = map[string][]ClashResult{}
)

// clashResults reads every frame of the recording with a fresh tracker; the
// result is kept because reading frames is the slow part.
func clashResults(t testing.TB, name string) []ClashResult {
	clashMu.Lock()
	defer clashMu.Unlock()
	if r, ok := clashCache[name]; ok {
		return r
	}
	var tr ClashTracker
	var out []ClashResult
	for i := 0; i < 349; i++ {
		out = append(out, tr.Detect(crop(clashFrame(t, i), clashBoxes[name]), float64(i)/60))
	}
	clashCache[name] = out
	return out
}

// clashPress is one click: where the needle is when the game gets it, and the
// arc it was aimed at.
type clashPress struct {
	frame           int
	start, width, d float64 // arc, and the needle's distance from its middle
}

// replayClash runs the controller over the recording. The click is taken to
// reach the game lat seconds after it is sent, where the needle then is read
// from the recording's own next frames.
func replayClash(t *testing.T, name string, lead, lat float64) []clashPress {
	rs := clashResults(t, name)
	c := NewClashController()
	var out []clashPress
	for i, r := range rs {
		if !c.Step(r, float64(i)/60, lead) {
			continue
		}
		// the needle lat seconds later, between two frames that both show it
		f := float64(i) + lat*60
		j := int(f)
		land := math.NaN()
		if j+1 < len(rs) && rs[j].HasNeedle && rs[j+1].HasNeedle {
			if step := norm180(rs[j+1].Needle - rs[j].Needle); step > 0 && step < 20 {
				land = rs[j].Needle + step*(f-float64(j))
			}
		}
		if math.IsNaN(land) {
			v, _ := c.speed()
			land = r.Needle + v*lat
		}
		out = append(out, clashPress{i, c.arcStart, c.arcWidth, norm180(land - (c.arcStart + c.arcWidth/2))})
	}
	return out
}

func TestClashDetectOnRecording(t *testing.T) {
	// Five arcs, each narrower than the last, and none seen before the round starts.
	want := []struct{ start, width float64 }{{125, 101}, {33, 78}, {303, 61}, {165, 46}, {96, 35}}
	for name := range clashBoxes {
		rs := clashResults(t, name)
		for k, w := range want {
			seen := 0
			for _, r := range rs {
				if r.HasArc && math.Abs(norm180(r.ArcStart-w.start)) <= 12 && math.Abs(r.ArcWidth-w.width) <= 12 {
					seen++
				}
			}
			if seen < 8 {
				t.Errorf("%s: arc %d (%.0f+%.0f) seen in only %d frames", name, k+1, w.start, w.width, seen)
			}
		}
		rings := 0
		for i, r := range rs {
			if r.HasRing {
				rings++
			} else if i >= 190 && i <= 222 {
				t.Errorf("%s: ring lost at frame %d", name, i)
			}
			if i < 15 && (r.HasRing || r.HasArc || r.HasNeedle) {
				t.Errorf("%s: something seen at frame %d before the dial shows", name, i)
			}
			if i > 235 && (r.HasRing || r.HasArc || r.HasNeedle) {
				t.Errorf("%s: something seen at frame %d after the dial is gone", name, i)
			}
		}
		t.Logf("%s: ring seen in %d of %d frames", name, rings, len(rs))
	}
}

func TestClashReplay(t *testing.T) {
	for _, name := range []string{"tight", "loose", "offset", "screen"} {
		for _, lat := range []float64{0, 0.02, 0.04, 0.06, 0.08, 0.10} {
			ps := replayClash(t, name, lat, lat)
			inside := 0
			for _, p := range ps {
				if math.Abs(p.d) <= p.width/2 {
					inside++
				}
			}
			t.Logf("%s latency %3.0f ms: %d clicks, %d inside the arc", name, lat*1000, len(ps), inside)
			if name == "tight" && lat == 0.06 {
				for _, p := range ps {
					t.Logf("   frame %d arc %.0f+%.0f off centre %.1f deg (arc half-width %.0f)", p.frame, p.start, p.width, p.d, p.width/2)
				}
			}
		}
	}
}
