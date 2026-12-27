package main

import (
	"math"
	"math/rand"
	"testing"
)

// A small imitation of the dial game, drawn the way it looks on screen: a
// dark band, an orange arc that turns pale next to the needle, and a white
// needle with a grey trail, spinning at 585 degrees a second.
type clashGame struct {
	size, band float64
	speed      float64
	arcs       [5][2]float64 // start, width
	round      int
	phase      int     // 0 arc showing, 1 flash, 2 empty, 3 finished
	until      float64 // when the flash or the gap ends
	theta0     float64
	hits       int
	rng        *rand.Rand
}

func newClashGame(rng *rand.Rand) *clashGame {
	g := &clashGame{size: 150, band: 11, speed: 585, rng: rng, theta0: rng.Float64() * 360}
	for i, w := range []float64{102, 80, 57, 48, 36} {
		g.arcs[i] = [2]float64{rng.Float64() * 360, w}
	}
	return g
}

func (g *clashGame) needle(t float64) float64 { return norm360(g.theta0 + g.speed*t) }

func (g *clashGame) inArc(a float64, k int) bool {
	return norm360(a-g.arcs[k][0]) <= g.arcs[k][1]
}

// click is the moment the game receives a click.
func (g *clashGame) click(t float64) {
	if g.phase == 0 && g.inArc(g.needle(t), g.round) {
		g.hits++
		g.phase, g.until = 1, t+0.05
	}
}

func (g *clashGame) advance(t float64) {
	switch {
	case g.phase == 1 && t >= g.until:
		g.phase, g.until = 2, g.until+0.03
		g.round++
	case g.phase == 2 && t >= g.until:
		if g.round >= 5 {
			g.phase = 3
		} else {
			g.phase = 0
		}
	}
}

func (g *clashGame) render(t float64) Frame {
	n := int(g.size)
	f := Frame{W: n, H: n, Pix: make([]byte, n*n*4)}
	c, R := g.size/2, 62.8
	nd := g.needle(t)
	set := func(x, y, r, gg, b int) {
		i := (y*n + x) * 4
		f.Pix[i], f.Pix[i+1], f.Pix[i+2], f.Pix[i+3] = byte(b), byte(gg), byte(r), 255
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx, dy := float64(x)+0.5-c, float64(y)+0.5-c
			r := math.Hypot(dx, dy)
			a := norm360(math.Atan2(dx, -dy) * 180 / math.Pi)
			j := g.rng.Intn(7) - 3
			// scenery behind the dial
			cr, cg, cb := 70+j+x/6, 110+j+y/8, 60+j
			if r < R-g.band/2-2 {
				cr, cg, cb = 115+j, 45+j, 100+j // inside the ring, purple like the game's
			}
			inBand := math.Abs(r-R) <= g.band/2
			if inBand {
				cr, cg, cb = 33+j, 32+j, 50+j
				if g.phase == 0 && g.inArc(a, g.round) {
					cr, cg, cb = 231+j, 157+j, 59+j
					if behind := norm360(nd - a); behind < 30 && behind > 0 {
						k := int(behind * 3) // paler the closer to the needle
						cr, cg, cb = 245+j, 203+k/3+j, 110+k+j
					}
				}
				if g.phase == 1 && g.inArc(a, g.round) {
					cr, cg, cb = 250+j, 253+j/2, 252+j/2
				}
			}
			if g.phase != 3 && r > R-g.band/2-2 && r < R+g.band/2+2 {
				if d := norm180(a - nd); math.Abs(d) < 3.5 {
					cr, cg, cb = 252+j/2, 253+j/2, 250+j/2
				} else if behind := norm360(nd - a); behind < 20 && !(g.phase == 0 && g.inArc(a, g.round)) && inBand {
					v := 33 + int(100*(1-behind/20))
					cr, cg, cb = v, v, v+10
				}
			}
			set(x, y, clamp8(cr), clamp8(cg), clamp8(cb))
		}
	}
	return f
}

func clamp8(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// playClash runs the real tracker and controller against the imitation. A
// click takes lat seconds to arrive; the bot is told the latency is lead.
func playClash(seed int64, rate, lat, lead float64) (hits, clicks int, done bool) {
	rng := rand.New(rand.NewSource(seed))
	g := newClashGame(rng)
	var tr ClashTracker
	c := NewClashController()
	type pending struct{ at float64 }
	var queue []pending
	t := 0.0
	g.phase, g.until = 2, 0.7 // empty at first, then the first arc shows
	for ; t < 14 && g.phase != 3; t += (0.8 + 0.4*rng.Float64()) / rate {
		for len(queue) > 0 && queue[0].at <= t {
			g.advance(queue[0].at)
			g.click(queue[0].at)
			queue = queue[1:]
		}
		g.advance(t)
		r := tr.Detect(g.render(t), t)
		if c.Step(r, t, lead) {
			clicks++
			queue = append(queue, pending{t + lat})
		}
	}
	return g.hits, clicks, g.phase == 3
}

func TestClashSimulation(t *testing.T) {
	for _, rate := range []float64{60, 120, 250} {
		for _, lat := range []float64{0.03, 0.06, 0.09} {
			for _, off := range []float64{-0.015, 0, 0.015} {
				missed, extra := 0, 0
				const runs = 12
				for s := int64(1); s <= runs; s++ {
					hits, clicks, done := playClash(s, rate, lat, lat+off)
					if hits != 5 || !done {
						missed++
						t.Logf("rate %.0f latency %.0f ms lead %+.0f ms seed %d: %d hits, %d clicks, finished %v", rate, lat*1000, off*1000, s, hits, clicks, done)
					}
					if clicks > 5 {
						extra += clicks - 5
					}
				}
				if missed > 0 {
					t.Errorf("rate %.0f latency %.0f ms lead error %+.0f ms: %d of %d runs did not finish", rate, lat*1000, off*1000, missed, runs)
				}
				if off == 0 && extra > 0 {
					t.Errorf("rate %.0f latency %.0f ms: %d extra clicks with an exact lead", rate, lat*1000, extra)
				}
				if extra > 0 {
					t.Logf("rate %.0f latency %.0f ms lead error %+.0f ms: %d extra clicks in %d runs", rate, lat*1000, off*1000, extra, runs)
				}
			}
		}
	}
}
