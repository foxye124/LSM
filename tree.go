// Tree cutting: a marker sweeps across a track with a gold zone. The bot
// presses once when the marker reaches the bright middle of the zone.
package main

// TreeResult says where the zone and the marker are, in pixels from the left
// of the captured picture.
type TreeResult struct {
	HasZone, HasHit, HasMarker bool
	ZoneLo, ZoneHi             float64 // the whole gold zone
	HitLo, HitHi               float64 // its bright middle
	MarkerX                    float64
}

// Target is the best place to hit: the middle of the bright part.
func (r TreeResult) Target() float64 {
	if r.HasHit {
		return (r.HitLo + r.HitHi) / 2
	}
	return (r.ZoneLo + r.ZoneHi) / 2
}

// HalfWidth is how far from the target a hit still lands in the bright part.
func (r TreeResult) HalfWidth() float64 {
	if r.HasHit {
		return (r.HitHi - r.HitLo) / 2
	}
	return (r.ZoneHi - r.ZoneLo) / 6
}

// Colours measured from a recording: zone about (104,80,19), bright middle
// about (190,135,7), marker line (137,148,148) and ring (205,206,206).
func isGold(r, g, b int) bool {
	return r >= 80 && g >= 55 && b <= 60 && r > g && r-b >= 55 && g-b >= 30
}

func isBrightGold(r, g, b int) bool { return isGold(r, g, b) && r >= 150 && g >= 100 && r-b >= 120 }

func isLightGrey(r, g, b int) bool {
	lo, hi := min(r, g, b), max(r, g, b)
	return lo >= 110 && hi-lo <= 40
}

// DetectTree locates the zone, then the marker inside the zone's rows.
func DetectTree(f Frame) TreeResult {
	var res TreeResult
	if f.W < 40 || f.H < 6 || len(f.Pix) < f.W*f.H*4 {
		return res
	}
	// Rows that contain both the dark and the bright part of the zone.
	rowOn := make([]bool, f.H)
	for y := 0; y < f.H; y++ {
		dark, bright, run, longest := 0, 0, 0, 0
		for x := 0; x < f.W; x++ {
			r, g, b := f.rgb(x, y)
			switch {
			case isBrightGold(r, g, b):
				bright++
				run++
			case isGold(r, g, b):
				dark++
				run++
			default:
				run = 0
			}
			longest = max(longest, run)
		}
		// Letters and icons are gold too, but never a long unbroken strip.
		rowOn[y] = bright >= 6 && dark >= 12 && longest >= 24
	}
	band, ok := widest(spans(rowOn, 1), 5, f.H)
	if !ok {
		return res
	}
	h := band.width()

	gold := make([]bool, f.W)
	bright := make([]bool, f.W)
	for x := 0; x < f.W; x++ {
		g, br := 0, 0
		for y := band.from; y <= band.to; y++ {
			r, gg, b := f.rgb(x, y)
			if isBrightGold(r, gg, b) {
				br++
				g++
			} else if isGold(r, gg, b) {
				g++
			}
		}
		gold[x] = g*2 >= h
		bright[x] = br*2 >= h
	}
	// The marker hides a few columns, so bridge gaps up to its width.
	zone, ok := widest(spans(gold, h), h, f.W)
	if !ok {
		return res
	}
	res.HasZone, res.ZoneLo, res.ZoneHi = true, float64(zone.from), float64(zone.to)
	for x := 0; x < f.W; x++ {
		if x < zone.from || x > zone.to {
			bright[x] = false
		}
	}
	if hit, ok := widest(spans(bright, h), 3, zone.width()); ok {
		res.HasHit, res.HitLo, res.HitHi = true, float64(hit.from), float64(hit.to)
	}

	// The marker is a small light grey ring inside the track. Look for it
	// only near the zone, and leave out the outermost rows, where the track's
	// border blends in.
	y0, y1 := band.from, band.to
	if h >= 8 {
		y0, y1 = y0+1, y1-1
	}
	rows := y1 - y0 + 1
	zw := zone.width()
	from, to := max(0, zone.from-zw*7/2), min(f.W-1, zone.to+zw*7/2)
	ring := make([]bool, f.W)
	for x := from; x <= to; x++ {
		n := 0
		for y := y0; y <= y1; y++ {
			if isLightGrey(f.rgb(x, y)) {
				n++
			}
		}
		ring[x] = n*10 >= rows*3
	}
	if m, ok := widest(spans(ring, 1), max(2, h/4), h); ok {
		res.HasMarker, res.MarkerX = true, m.center()
	}
	return res
}

// TreeController decides when to press. It follows the marker's speed, so it
// can press a little early to make up for the delay between pressing and the
// game reacting.
type TreeController struct {
	hist     []sample // marker position over the last moments
	armed    bool     // allowed to press in this round
	lostFrom float64  // when the marker or zone was last missing
	geo      TreeResult
	hasGeo   bool
}

const (
	treeHistory  = 0.12 // seconds of marker positions used to measure speed
	treeNewRound = 0.15 // marker or zone missing this long means a new round
	treeMinSpeed = 30.0 // pixels per second; slower is not a sweep
)

// speed is a straight-line fit through the recent positions.
func (c *TreeController) speed() (v float64, ok bool) {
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

// remember keeps the widest zone seen this round. The zone does not move
// during a round, but the marker hides part of it as it passes over.
func (c *TreeController) remember(r TreeResult) {
	if c.hasGeo && abs(c.geo.Target()-r.Target()) <= c.geo.HalfWidth()+5 {
		c.geo.ZoneLo, c.geo.ZoneHi = min(c.geo.ZoneLo, r.ZoneLo), max(c.geo.ZoneHi, r.ZoneHi)
		if r.HasHit && c.geo.HasHit {
			c.geo.HitLo, c.geo.HitHi = min(c.geo.HitLo, r.HitLo), max(c.geo.HitHi, r.HitHi)
		} else if r.HasHit {
			c.geo.HasHit, c.geo.HitLo, c.geo.HitHi = true, r.HitLo, r.HitHi
		}
		return
	}
	c.geo, c.hasGeo = r, true
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func (c *TreeController) newRound() {
	c.armed, c.hist, c.hasGeo = true, c.hist[:0], false
}

// Step returns true when the key should be pressed now. lead is how many
// seconds before reaching the target the press should happen.
func (c *TreeController) Step(r TreeResult, now, lead float64) bool {
	if !r.HasZone || !r.HasMarker {
		if c.lostFrom == 0 {
			c.lostFrom = now
		}
		if now-c.lostFrom >= treeNewRound {
			c.newRound()
		}
		return false
	}
	c.lostFrom = 0
	c.remember(r)
	half := c.geo.HalfWidth()
	// A marker that jumps back to the start is a new round.
	if n := len(c.hist); n > 0 {
		jump, dir := r.MarkerX-c.hist[n-1].err, c.speedSign()
		if (jump < 0 && dir > 0 || jump > 0 && dir < 0) && abs(jump) > 4*half+10 {
			c.hist, c.armed = c.hist[:0], true
		}
	}
	c.hist = append(c.hist, sample{now, r.MarkerX})
	for len(c.hist) > 2 && now-c.hist[0].t > treeHistory {
		c.hist = c.hist[1:]
	}
	v, ok := c.speed()
	if !c.armed || !ok || abs(v) < treeMinSpeed {
		return false
	}
	target := c.geo.Target()
	ahead := r.MarkerX + v*lead
	late := ahead - target // how far past the target the marker would be
	if v < 0 {
		late = target - ahead
	}
	if late < 0 {
		return false // not there yet
	}
	c.armed = false
	// A press that lands anywhere in the zone is worth making, even a little
	// late: a miss costs the same as no press. Past the zone, do not bother.
	room := c.geo.ZoneHi - target
	if v < 0 {
		room = target - c.geo.ZoneLo
	}
	return late <= room-2
}

func (c *TreeController) speedSign() float64 {
	if v, ok := c.speed(); ok {
		return v
	}
	return 0
}

// NewTreeController starts allowed to press.
func NewTreeController() *TreeController { return &TreeController{armed: true} }
