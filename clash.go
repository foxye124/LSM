// Clash: a round dial. A white needle spins round a dark ring and an orange
// arc sits in a random place on it. One click while the needle is inside the
// arc, then the next arc appears. Angles are in degrees, clockwise from 12
// o'clock.
package main

import "math"

// ClashGeo says where the ring is in the captured picture.
type ClashGeo struct {
	CX, CY float64 // centre, in pixels from the picture's top left
	R      float64 // radius of the middle of the dark band
	T      float64 // thickness of the band
}

// ClashResult is what one picture shows.
type ClashResult struct {
	HasRing, HasArc, HasNeedle bool
	ArcStart, ArcWidth         float64
	Needle                     float64
}

// Colours measured from a recording: band about (33,32,50), arc from orange
// (231,157,59) through light orange (255,204,118) to cream (255,234,206),
// needle white (253,253,250).
func isBand(r, g, b int) bool { return r <= 62 && g <= 62 && b <= 76 }

// The arc turns pale cream next to the needle, (255,241,217), so it is told
// from the needle's neutral white by having less blue than red.
func isArc(r, g, b int) bool {
	return r >= 200 && g >= 130 && r >= g && r-b >= 25 && !isNeedle(r, g, b)
}

func isNeedle(r, g, b int) bool { return min(r, g, b) >= 225 && max(r, g, b)-min(r, g, b) <= 20 }

func bandLike(r, g, b int) bool { return isBand(r, g, b) || isArc(r, g, b) || isNeedle(r, g, b) }

var sinTab, cosTab [360]float64

func init() {
	for a := range sinTab {
		sinTab[a], cosTab[a] = math.Sincos(float64(a) * math.Pi / 180)
	}
}

func norm180(a float64) float64 { return a - 360*math.Floor((a+180)/360) }
func norm360(a float64) float64 { return a - 360*math.Floor(a/360) }

// ---------------------------------------------------------------- finding the ring

// FindRing looks for the ring's dark band anywhere in the picture. Along any
// row through a ring, the band is crossed twice and the middle of the two
// crossings is the ring's centre column; the same goes for columns. Many rows
// agreeing on one centre is what gives the ring away.
func FindRing(f Frame) (ClashGeo, bool) {
	if f.W < 60 || f.H < 60 || len(f.Pix) < f.W*f.H*4 {
		return ClashGeo{}, false
	}
	on := make([]bool, f.W*f.H)
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			on[y*f.W+x] = bandLike(f.rgb(x, y))
		}
	}
	const minGap, maxGap = 40, 480 // distance between the two crossings (2 x radius)
	votes := func(n, length int, at func(i, j int) bool) []int {
		h := make([]int, 2*length+3)
		var mid []int
		for i := 0; i < n; i++ {
			mid = mid[:0]
			for j := 0; j < length; {
				if !at(i, j) {
					j++
					continue
				}
				k := j
				for k < length && at(i, k) {
					k++
				}
				if w := k - j; w >= 3 && w <= 60 {
					mid = append(mid, j+k-1) // twice the centre of the run
				}
				j = k
			}
			if len(mid) > 24 {
				continue // too busy to mean anything
			}
			for a := 0; a < len(mid); a++ {
				for b := a + 1; b < len(mid); b++ {
					if d := mid[b] - mid[a]; d >= minGap && d <= maxGap {
						h[(mid[a]+mid[b])/2]++ // twice the centre of the pair, as an index
					}
				}
			}
		}
		return h
	}
	hx := votes(f.H, f.W, func(y, x int) bool { return on[y*f.W+x] })
	hy := votes(f.W, f.H, func(x, y int) bool { return on[y*f.W+x] })

	peaks := func(h []int) []float64 { // up to two best centres, in pixels
		type pk struct {
			at, n int
		}
		var best [2]pk
		for i := 1; i+1 < len(h); i++ {
			n := h[i-1] + h[i] + h[i+1]
			if n > best[0].n {
				best[1], best[0] = best[0], pk{i, n}
			} else if n > best[1].n && abs(float64(i-best[0].at)) > 6 {
				best[1] = pk{i, n}
			}
		}
		var out []float64
		for _, p := range best {
			if p.n >= 30 {
				// weighted middle of the three bins, then bins are 2x pixels
				w := float64(h[p.at-1] + h[p.at] + h[p.at+1])
				m := (float64(p.at-1)*float64(h[p.at-1]) + float64(p.at)*float64(h[p.at]) + float64(p.at+1)*float64(h[p.at+1])) / w
				out = append(out, m/2)
			}
		}
		return out
	}
	var best ClashGeo
	bestScore := 0.0
	for _, cx := range peaks(hx) {
		for _, cy := range peaks(hy) {
			if g, score, ok := fitRadius(f, cx, cy); ok && score > bestScore {
				best, bestScore = g, score
			}
		}
	}
	return best, bestScore > 0
}

// fitRadius finds the radius at which a circle around (cx, cy) runs along
// band-coloured pixels, and checks that the band has the dial's proportions.
func fitRadius(f Frame, cx, cy float64) (ClashGeo, float64, bool) {
	rMax := math.Min(240, math.Min(cx, math.Min(cy, math.Min(float64(f.W)-cx, float64(f.H)-cy))))
	if rMax < 20 {
		return ClashGeo{}, 0, false
	}
	n := int((rMax-16)*2) + 1
	prof := make([]float64, n)
	for i := range prof {
		r := 16 + float64(i)/2
		hit := 0
		for a := 0; a < 360; a += 2 {
			x, y := int(math.Round(cx+r*sinTab[a])), int(math.Round(cy-r*cosTab[a]))
			if x >= 0 && y >= 0 && x < f.W && y < f.H && bandLike(f.rgb(x, y)) {
				hit++
			}
		}
		prof[i] = float64(hit) / 180
	}
	peak := 0
	for i := range prof {
		if prof[i] > prof[peak] {
			peak = i
		}
	}
	if prof[peak] < 0.6 {
		return ClashGeo{}, 0, false
	}
	lo, hi := peak, peak
	for lo > 0 && prof[lo-1] >= prof[peak]*0.6 {
		lo--
	}
	for hi+1 < n && prof[hi+1] >= prof[peak]*0.6 {
		hi++
	}
	rLo, rHi := 16+float64(lo)/2, 16+float64(hi)/2
	mid, thick := (rLo+rHi)/2, rHi-rLo+0.5
	// the game's band is about 0.18 of its radius thick
	if mid < 20 || thick < 0.10*mid || thick > 0.30*mid {
		return ClashGeo{}, 0, false
	}
	return ClashGeo{cx, cy, mid, thick}, prof[peak], true
}

// ---------------------------------------------------------------- reading a picture

// arcRuns returns the runs of true values around the circle, joining runs
// that are no more than gap apart. Each run is a start angle and a length.
func arcRuns(on *[360]bool, gap int) [][2]int {
	// Begin the scan in the middle of the longest stretch of false values, so
	// that no run is cut in two by the start of the scan.
	start, bestOff := -1, 0
	for a := 0; a < 360; a++ {
		if on[a] || !on[(a+359)%360] {
			continue
		}
		n := 0
		for n < 360 && !on[(a+n)%360] {
			n++
		}
		if n > bestOff {
			start, bestOff = a, n
		}
	}
	if start < 0 {
		for a := 0; a < 360; a++ {
			if !on[a] {
				return nil // nothing is on
			}
		}
		return [][2]int{{0, 360}}
	}
	var runs [][2]int
	first, last := 0, -1000
	for i := 0; i < 360; i++ {
		a := (start + bestOff + i) % 360
		if !on[a] {
			continue
		}
		if len(runs) > 0 && i-last-1 <= gap {
			runs[len(runs)-1][1] = i - first + 1
		} else {
			first = i
			runs = append(runs, [2]int{a, 1})
		}
		last = i
	}
	return runs
}

// DetectClash reads the needle and the arc from a picture, given the ring.
func DetectClash(f Frame, g ClashGeo) ClashResult {
	var res ClashResult
	var band, arc, needle [360]bool
	radii := [3]float64{g.R - 0.28*g.T, g.R, g.R + 0.28*g.T}
	nBand := 0
	for a := 0; a < 360; a++ {
		var nb, na, nn int
		for _, r := range radii {
			x, y := int(math.Round(g.CX+r*sinTab[a])), int(math.Round(g.CY-r*cosTab[a]))
			if x < 0 || y < 0 || x >= f.W || y >= f.H {
				continue
			}
			switch cr, cg, cb := f.rgb(x, y); {
			case isNeedle(cr, cg, cb):
				nn++
			case isArc(cr, cg, cb):
				na++
			case isBand(cr, cg, cb):
				nb++
			}
		}
		needle[a], arc[a] = nn >= 2, na >= 2
		band[a] = nb+na+nn >= 2
		if band[a] {
			nBand++
		}
	}
	if nBand < 360*7/10 {
		return res
	}
	res.HasRing = true
	// The needle crossing the arc splits it, so join runs a few degrees apart.
	best := [2]int{}
	for _, r := range arcRuns(&arc, 7) {
		if r[1] > best[1] {
			best = r
		}
	}
	if best[1] >= 10 {
		res.HasArc, res.ArcStart, res.ArcWidth = true, float64(best[0]), float64(best[1])
	}
	var nbest [2]int
	for _, r := range arcRuns(&needle, 0) {
		if r[1] > nbest[1] && r[1] <= 14 {
			nbest = r
		}
	}
	if nbest[1] > 0 {
		res.HasNeedle = true
		res.Needle = norm360(float64(nbest[0]) + float64(nbest[1]-1)/2)
	}
	return res
}

// ClashTracker finds the ring once, then reads every picture with it. The
// ring stays in the same place, so it is only searched for when it is not
// known, and forgotten when it has been gone for a while.
type ClashTracker struct {
	geo                ClashGeo
	locked             bool
	lastTry, lostSince float64
	tried, lost        bool
}

// Geo is the ring found so far.
func (t *ClashTracker) Geo() (ClashGeo, bool) { return t.geo, t.locked }

func (t *ClashTracker) Detect(f Frame, now float64) ClashResult {
	if !t.locked {
		if t.tried && now-t.lastTry < 0.08 {
			return ClashResult{}
		}
		t.tried, t.lastTry = true, now
		g, ok := FindRing(f)
		if !ok {
			return ClashResult{}
		}
		t.geo, t.locked, t.lost = g, true, false
	}
	r := DetectClash(f, t.geo)
	if r.HasRing {
		t.lost = false
		return r
	}
	if !t.lost {
		t.lost, t.lostSince = true, now
	}
	if now-t.lostSince > 0.5 {
		t.locked = false // gone: search again when something shows up
	}
	return r
}

// ---------------------------------------------------------------- deciding when to click

const (
	clashHistory  = 0.12  // seconds of needle positions used to measure speed
	clashMinSpeed = 100.0 // degrees per second; slower is not a spinning needle
	clashNewArc   = 0.03  // no arc for this long: the next arc is a new round
	clashRetry    = 0.45  // a click that did not clear the arc may be repeated after this
	clashSameArc  = 14.0  // degrees of difference that still count as the same arc
)

// ClashController clicks once per arc, when the needle is about to reach the
// middle of it. It follows the needle's speed, so it can click a little early
// to make up for the delay between clicking and the game reacting.
type ClashController struct {
	hist               []sample // unwrapped needle angle over the last moments
	lastRaw            float64
	hasArc, armed      bool
	arcStart, arcWidth float64
	lostFrom           float64
	pressedAt          float64
	needleLost         float64
	rejected, seen     int
	rearmAt            float64
}

// NewClashController starts allowed to click.
func NewClashController() *ClashController { return &ClashController{armed: true} }

func (c *ClashController) track(r ClashResult, now float64) {
	if !r.HasNeedle {
		if c.needleLost == 0 {
			c.needleLost = now
		}
		if now-c.needleLost > 0.15 {
			c.hist = c.hist[:0]
		}
		return
	}
	c.needleLost = 0
	un := r.Needle
	if n := len(c.hist); n > 0 {
		if now-c.hist[n-1].t > 0.1 { // too long since the last reading to follow it round
			c.hist = c.hist[:0]
		} else {
			un = c.hist[n-1].err + norm180(r.Needle-c.lastRaw)
			// A reading far from where the needle should be is something else
			// that is white, such as the flash when an arc is hit: skip it.
			if v, ok := c.speed(); ok && n >= 4 {
				if abs(un-(c.hist[n-1].err+v*(now-c.hist[n-1].t))) > 40 {
					if c.rejected++; c.rejected < 6 {
						return
					}
					c.hist, un = c.hist[:0], r.Needle
				}
			}
		}
	}
	c.rejected = 0
	c.lastRaw = r.Needle
	c.hist = append(c.hist, sample{now, un})
	for len(c.hist) > 2 && now-c.hist[0].t > clashHistory {
		c.hist = c.hist[1:]
	}
}

// speed is a straight-line fit through the recent needle positions.
func (c *ClashController) speed() (v float64, ok bool) {
	n := len(c.hist)
	if n < 3 || c.hist[n-1].t-c.hist[0].t < 0.03 {
		return 0, false
	}
	var st, sx, stt, stx float64
	for _, s := range c.hist {
		st, sx, stt, stx = st+s.t, sx+s.err, stt+s.t*s.t, stx+s.t*s.err
	}
	fn := float64(n)
	den := fn*stt - st*st
	if den <= 0 {
		return 0, false
	}
	return (fn*stx - st*sx) / den, true
}

// remember keeps the widest arc seen: the needle hides a little of the arc as
// it passes over it. A reading that mostly lies outside the arc kept so far
// is a different arc, and the one kept is replaced.
func (c *ClashController) remember(r ClashResult, now, lead float64) {
	if c.hasArc {
		off := norm180(r.ArcStart - c.arcStart) // where this reading starts, from where the kept arc starts
		inside := math.Min(off+r.ArcWidth, c.arcWidth) - math.Max(off, 0)
		// Grow the arc only when the reading reaches a little past it.
		if inside >= 0.6*r.ArcWidth && off >= -clashSameArc && off+r.ArcWidth <= c.arcWidth+clashSameArc {
			lo, hi := math.Min(0, off), math.Max(c.arcWidth, off+r.ArcWidth)
			c.arcStart, c.arcWidth = norm360(c.arcStart+lo), hi-lo
			c.seen++
			return
		}
	}
	c.arcStart, c.arcWidth, c.hasArc, c.seen = r.ArcStart, r.ArcWidth, true, 1
	// A click is still on its way to the game, or the arc is still going
	// away: a changed reading in that time is not a new round, so wait.
	if hold := c.pressedAt + math.Max(lead, 0.05) + 0.12; now < hold {
		c.rearmAt = hold
	} else {
		c.armed = true
	}
}

// Step returns true when the mouse should be clicked now. lead is how many
// seconds before the needle reaches the middle of the arc to click.
func (c *ClashController) Step(r ClashResult, now, lead float64) bool {
	c.track(r, now)
	if !r.HasRing || !r.HasArc {
		if c.lostFrom == 0 {
			c.lostFrom = now
		}
		if now-c.lostFrom >= clashNewArc {
			c.hasArc, c.armed, c.rearmAt = false, true, 0
		}
		return false
	}
	c.lostFrom = 0
	c.remember(r, now, lead)
	if c.rearmAt != 0 && now >= c.rearmAt {
		c.armed, c.rearmAt = true, 0
	}
	if !c.armed && now-c.pressedAt >= clashRetry {
		c.armed = true
	}
	// An arc seen once may be a half-seen one; wait for a second look.
	if !c.armed || !r.HasNeedle || c.seen < 2 {
		return false
	}
	v, ok := c.speed()
	if !ok || abs(v) < clashMinSpeed {
		return false
	}
	centre := c.arcStart + c.arcWidth/2
	landing := c.hist[len(c.hist)-1].err + v*lead
	d := norm180(landing - centre) // where the click would land, from the middle
	if v < 0 {
		d = -d
	}
	// Click at the sample that lands closest to the middle: a sample later the
	// needle will have moved on by v*dt.
	step := 0.0
	if n := len(c.hist); n >= 2 {
		step = abs(v) * (c.hist[n-1].t - c.hist[n-2].t)
	}
	if d < -math.Min(6, step/2) || d > c.arcWidth/2-1.5 {
		return false
	}
	c.armed, c.pressedAt, c.rearmAt = false, now, 0
	return true
}
