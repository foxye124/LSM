package main

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand"
	"os"
	"testing"
)

const frameDir = "/tmp/claude-0/-home-claude/488d8440-34b9-5611-ba89-663ca924185d/scratchpad/full"

func frameAt(t *testing.T, i int) image.Image {
	f, err := os.Open(fmt.Sprintf("%s/f_%03d.png", frameDir, i+1))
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

// The recording is 1280x720; the track's inner rows are 536-547.
var treeBoxes = map[string]image.Rectangle{
	"tight":  image.Rect(479, 534, 802, 550),
	"loose":  image.Rect(440, 490, 880, 580),
	"wide":   image.Rect(300, 500, 1000, 600),
	"screen": image.Rect(0, 0, 1280, 720),
}

func TestTreeDetectOnRecording(t *testing.T) {
	for name, box := range treeBoxes {
		seen, missing := 0, 0
		var xs []float64
		for i := 0; i < 251; i++ {
			r := DetectTree(crop(frameAt(t, i), box))
			if !r.HasZone {
				continue
			}
			if i == 100 {
				t.Logf("%s frame 100: zone %.0f-%.0f bright %.0f-%.0f marker %v %.0f", name,
					r.ZoneLo+float64(box.Min.X), r.ZoneHi+float64(box.Min.X),
					r.HitLo+float64(box.Min.X), r.HitHi+float64(box.Min.X), r.HasMarker, r.MarkerX+float64(box.Min.X))
			}
			if math.Abs(r.ZoneHi+float64(box.Min.X)-685) > 3 ||
				math.Abs(r.HitHi+float64(box.Min.X)-655) > 3 {
				t.Errorf("%s frame %d: zone %.0f-%.0f bright %.0f-%.0f", name, i, r.ZoneLo, r.ZoneHi, r.HitLo, r.HitHi)
			}
			if r.HasMarker {
				seen++
				xs = append(xs, r.MarkerX+float64(box.Min.X))
			} else {
				missing++
			}
		}
		t.Logf("%s: zone found with marker in %d frames, without marker in %d", name, seen, missing)
		if seen < 100 {
			t.Errorf("%s: marker seen in only %d frames", name, seen)
		}
	}
}

type det struct {
	r TreeResult
	t float64
}

func detectAll(t *testing.T, box image.Rectangle) []det {
	var out []det
	for i := 0; i < 251; i++ {
		r := DetectTree(crop(frameAt(t, i), box))
		if r.HasZone {
			r.ZoneLo, r.ZoneHi = r.ZoneLo+float64(box.Min.X), r.ZoneHi+float64(box.Min.X)
			r.HitLo, r.HitHi = r.HitLo+float64(box.Min.X), r.HitHi+float64(box.Min.X)
			r.MarkerX += float64(box.Min.X)
		}
		out = append(out, det{r, float64(i) / 60})
	}
	return out
}

// Replays the recording through the controller. The game's reaction is
// simulated: a press at time t lands where the marker is at t+latency, taken
// from a straight line through that sweep's detections.
func TestTreeReplay(t *testing.T) {
	for _, name := range []string{"tight", "loose", "screen"} {
		ds := detectAll(t, treeBoxes[name])
		// straight-line model per sweep, from detections before the marker stops
		type sweep struct{ a, v, t0, t1 float64 }
		var sweeps []sweep
		var pts []det
		flush := func() {
			if len(pts) >= 10 {
				var st, sx, stt, stx float64
				for _, p := range pts {
					st, sx, stt, stx = st+p.t, sx+p.r.MarkerX, stt+p.t*p.t, stx+p.t*p.r.MarkerX
				}
				n := float64(len(pts))
				v := (n*stx - st*sx) / (n*stt - st*st)
				sweeps = append(sweeps, sweep{(sx - v*st) / n, v, pts[0].t, pts[len(pts)-1].t})
			}
			pts = nil
		}
		for _, d := range ds {
			if !d.r.HasMarker {
				if len(pts) > 0 && d.t-pts[len(pts)-1].t > 0.1 {
					flush()
				}
				continue
			}
			if n := len(pts); n > 0 && (d.r.MarkerX < pts[n-1].r.MarkerX-5 || d.t-pts[n-1].t > 0.1) {
				flush()
			}
			if n := len(pts); n > 0 && d.r.MarkerX == pts[n-1].r.MarkerX {
				continue // stopped
			}
			pts = append(pts, d)
		}
		flush()
		for _, s := range sweeps {
			t.Logf("%s: sweep %.2f-%.2f s, speed %.0f px/s", name, s.t0, s.t1, s.v)
		}
		for _, lead := range []float64{0.02, 0.04, 0.08} {
			for _, latency := range []float64{0, 0.02, 0.04, 0.06, 0.08, 0.1, 0.12} {
				c := NewTreeController()
				var hits []float64
				for _, d := range ds {
					if !c.Step(d.r, d.t, lead) {
						continue
					}
					for _, s := range sweeps {
						if d.t >= s.t0-0.05 && d.t <= s.t1+0.2 {
							hits = append(hits, s.a+s.v*(d.t+latency))
						}
					}
				}
				ok := 0
				for _, h := range hits {
					if h >= 624 && h <= 655 {
						ok++
					}
				}
				t.Logf("%s lead %2.0f ms, game delay %3.0f ms: %d presses, %d in the bright part %.0f", name, lead*1000, latency*1000, len(hits), ok, hits)
				if lead == 0.04 && latency >= 0.02 && latency <= 0.06 && (len(hits) != 3 || ok != 3) {
					t.Errorf("%s lead 40 ms, delay %.0f ms: %d presses, %d in the bright part", name, latency*1000, len(hits), ok)
				}
			}
		}
	}
}

// ---------------------------------------------------------------- synthetic

func frameOf(w, h int, fill func(x, y int) (r, g, b int)) Frame {
	f := Frame{W: w, H: h, Pix: make([]byte, w*h*4)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b := fill(x, y)
			i := (y*w + x) * 4
			f.Pix[i], f.Pix[i+1], f.Pix[i+2] = byte(b), byte(g), byte(r)
		}
	}
	return f
}

// A track like the game's: dark inside, border rows, gold zone with a bright
// middle, and a small ring as the marker. rowsH is the inner height.
func treeFrame(zoneL, markerX, rowsH int) Frame {
	const w, pad = 480, 6
	return frameOf(w, rowsH+2*pad+4, func(x, y int) (int, int, int) {
		top, bottom := pad, pad+rowsH+1
		switch {
		case y < top || y > bottom:
			return 0, 6, 10 // dark scenery
		case y == top || y == bottom:
			return 121, 140, 140 // border
		}
		in := y - top - 1
		zw, bw := rowsH*92/12, rowsH*32/12
		// the ring: 6 px wide at 12 rows, light with a dark middle
		rw := max(4, rowsH/2)
		if markerX >= 0 && x >= markerX-rw/2 && x < markerX-rw/2+rw && in >= rowsH/6 && in < rowsH-rowsH/6 {
			mid := in >= rowsH/2-1 && in <= rowsH/2+1 && x >= markerX-rw/4 && x < markerX+rw/4
			if !mid {
				return 205, 206, 206
			}
		}
		if x >= zoneL && x < zoneL+zw {
			if x >= zoneL+(zw-bw)/2 && x < zoneL+(zw-bw)/2+bw {
				return 190, 135, 7
			}
			return 104, 80, 19
		}
		return 15, 24, 31
	})
}

func TestTreeDetectSynthetic(t *testing.T) {
	bad, n := 0, 0
	for _, rows := range []int{10, 12, 18, 24} {
		zw := rows * 92 / 12
		for _, zoneL := range []int{20, 100, 200, 460 - zw} {
			for m := 8; m < 470; m += 3 {
				if m < zoneL-zw*5/2 || m > zoneL+zw+zw*5/2 {
					continue // the track is only about 3.5 zone widths long
				}
				r := DetectTree(treeFrame(zoneL, m, rows))
				n++
				bw := rows * 32 / 12
				want := float64(zoneL + zw/2)
				centre := (r.HitLo + r.HitHi) / 2
				rw := max(4, rows/2)
				covers := float64(m+rw/2) > float64(zoneL+(zw-bw)/2)-2 && float64(m-rw/2) < float64(zoneL+(zw+bw)/2)+2
				tol := 1.5
				if covers {
					tol = float64(rw) // the marker may hide an edge
				}
				if !r.HasZone || !r.HasMarker || math.Abs(r.MarkerX-float64(m)) > 1.5 ||
					math.Abs((r.ZoneLo+r.ZoneHi)/2-want) > float64(rw)/2+1.5 || math.Abs(centre-want) > tol {
					bad++
					if bad < 6 {
						t.Logf("rows %d zone %d marker %d: %+v", rows, zoneL, m, r)
					}
				}
			}
		}
	}
	t.Logf("%d pictures, %d wrong", n, bad)
	if bad > 0 {
		t.Fail()
	}
}

func TestTreeDetectNothing(t *testing.T) {
	water := frameOf(300, 40, func(x, y int) (int, int, int) { return 0, 77 + x%5, 110 })
	if r := DetectTree(water); r.HasZone || r.HasMarker {
		t.Fatalf("found something in plain water: %+v", r)
	}
	// a long orange bar (like a progress bar) is not a zone: no dark edges
	bar := frameOf(300, 40, func(x, y int) (int, int, int) {
		if y >= 15 && y < 21 && x > 20 && x < 280 {
			return 232, 160, 16
		}
		return 15, 24, 31
	})
	if r := DetectTree(bar); r.HasZone {
		t.Fatalf("a progress bar counted as the zone: %+v", r)
	}
}

// ---------------------------------------------------------------- simulated game

type simRound struct {
	pressed   int
	landed    float64
	inBright  bool
	zoneStart float64
}

// Plays the tree game: sweeps at speed v, a press lands `latency` later,
// then the marker freezes, the zone vanishes and a new round begins. The
// bot sees the world at random frame times, with noise and dropped detections.
func simulate(seed int64, v, latency, lead float64, startLate bool) []simRound {
	rng := rand.New(rand.NewSource(seed))
	c := NewTreeController()
	var rounds []simRound
	now := 0.0
	for round := 0; round < 30; round++ {
		zc := 90 + rng.Float64()*200
		zlo, zhi := zc-46, zc+46
		hlo, hhi := zc-16, zc+16
		sr := simRound{zoneStart: now}
		// round runs until the end of the track or the freeze
		t0, x0 := now, 8.0
		if startLate && round == 0 {
			x0 = zc + 70 // the bot starts after the marker has passed the whole zone
		}
		frozenAt, froze := 0.0, false
		var pressAt float64 = -1
		end := t0 + (340-x0)/v + 0.2
		for now < end+0.9 {
			now += 0.003 + rng.Float64()*0.017
			x := x0 + v*(now-t0)
			if pressAt >= 0 && now >= pressAt+latency && !froze {
				froze, frozenAt = true, now
				sr.landed = x0 + v*(pressAt+latency-t0)
				sr.inBright = sr.landed >= hlo && sr.landed <= hhi
			}
			if froze {
				x = x0 + v*(frozenAt-t0)
				x = sr.landed
			}
			var r TreeResult
			zoneVisible := (!froze && x < 340) || (froze && now-frozenAt < 0.4)
			if zoneVisible {
				r.HasZone, r.HasHit = true, true
				r.ZoneLo, r.ZoneHi, r.HitLo, r.HitHi = zlo, zhi, hlo, hhi
				if x > hlo-3 && x < zc {
					r.HitLo = x + 3 // the marker hides the left edge
				}
				if x < hhi+3 && x >= zc {
					r.HitHi = x - 3
				}
				if rng.Float64() > 0.04 { // an occasional missed detection
					r.HasMarker, r.MarkerX = true, x+(rng.Float64()-0.5)
				}
			}
			if c.Step(r, now, lead) {
				sr.pressed++
				if pressAt < 0 {
					pressAt = now
				}
			}
			if froze && now-frozenAt > 0.9 {
				break
			}
		}
		now += 0.1 + rng.Float64()*0.3 // the bar is gone for a moment
		for i := 0; i < 20; i++ {      // the bot keeps looking at an empty bar
			now += 0.01
			c.Step(TreeResult{}, now, lead)
		}
		rounds = append(rounds, sr)
	}
	return rounds
}

func TestTreeSimulatedGame(t *testing.T) {
	for _, v := range []float64{150, 215, 320, 480} {
		for _, latency := range []float64{0.02, 0.05, 0.09} {
			rounds := simulate(int64(v)+int64(latency*1000), v, latency, latency, false)
			ok, once := 0, 0
			for _, r := range rounds {
				if r.inBright {
					ok++
				}
				if r.pressed == 1 {
					once++
				}
			}
			t.Logf("speed %3.0f px/s, game delay %2.0f ms: %d/%d in the bright part, %d/%d pressed exactly once",
				v, latency*1000, ok, len(rounds), once, len(rounds))
			for i, r := range rounds {
				if !r.inBright || r.pressed != 1 {
					t.Logf("  round %d: pressed %d, landed %.1f (zone %.0f)", i, r.pressed, r.landed, r.zoneStart)
				}
			}
			if ok < len(rounds)*95/100 || once != len(rounds) {
				t.Errorf("speed %.0f delay %.0f: only %d/%d landed, %d pressed once", v, latency*1000, ok, len(rounds), once)
			}
		}
	}
}

// Starting after the marker has already passed the whole zone must skip that round
// rather than press at a bad moment, then carry on.
func TestTreeStartsLate(t *testing.T) {
	rounds := simulate(5, 215, 0.05, 0.05, true)
	if rounds[0].pressed != 0 {
		t.Errorf("pressed %d times when the marker was already past the zone", rounds[0].pressed)
	}
	for i, r := range rounds[1:] {
		if r.pressed != 1 || !r.inBright {
			t.Errorf("round %d: pressed %d, in bright part %v", i+1, r.pressed, r.inBright)
		}
	}
}

// A marker that stands still (frozen after a hit) or never moves is never pressed for.
func TestTreeIgnoresStillMarker(t *testing.T) {
	c := NewTreeController()
	for i := 0; i < 600; i++ {
		r := TreeResult{HasZone: true, HasHit: true, HasMarker: true, ZoneLo: 100, ZoneHi: 190, HitLo: 130, HitHi: 160, MarkerX: 144}
		if c.Step(r, float64(i)*0.01, 0.06) {
			t.Fatal("pressed for a marker that does not move")
		}
	}
}
