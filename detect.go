// Finds the fishing bar and the fish line in a captured picture.
package main

// Frame is a top-down BGRA picture of the selected screen area.
type Frame struct {
	W, H int
	Pix  []byte
}

// Result says where things are, in pixels from the left of the frame.
type Result struct {
	HasBar, HasFish bool
	BarX, FishX     float64
}

func (r Result) OK() bool { return r.HasBar && r.HasFish }

// Colours (R, G, B) measured from screenshots of the game.

// Empty dark track, about (25,27,30).
func isTrack(r, g, b int) bool {
	return r >= 14 && r <= 44 && g >= 14 && g <= 44 && b >= 14 && b <= 44 && b-r >= -6 && b-r <= 14
}

// Player bar: white on the fish, brown off the fish, with grey arrows on it.
func isBar(r, g, b int) bool {
	white := r >= 222 && g >= 222 && b >= 222
	brown := r >= 80 && r <= 112 && g >= 60 && g <= 88 && b >= 50 && b <= 80 && r-b >= 18
	arrow := r >= 112 && r <= 144 && g >= 112 && g <= 144 && b >= 112 && b <= 148 &&
		r-g <= 8 && g-r <= 8 && b-r >= -6 && b-r <= 12
	return white || brown || arrow
}

// Slate-blue fish line, about (72,83,101).
func isFish(r, g, b int) bool {
	return r >= 58 && r <= 88 && g >= 68 && g <= 96 && b >= 87 && b <= 116 && b-r >= 18
}

func (f Frame) rgb(x, y int) (int, int, int) {
	i := (y*f.W + x) * 4
	return int(f.Pix[i+2]), int(f.Pix[i+1]), int(f.Pix[i])
}

type span struct{ from, to int } // inclusive

func (s span) width() int      { return s.to - s.from + 1 }
func (s span) center() float64 { return float64(s.from+s.to) / 2 }

// spans returns the runs of true values, joining runs separated by <= gap.
func spans(on []bool, gap int) []span {
	var out []span
	for i, v := range on {
		if !v {
			continue
		}
		if n := len(out); n > 0 && i-out[n-1].to-1 <= gap {
			out[n-1].to = i
		} else {
			out = append(out, span{i, i})
		}
	}
	return out
}

func widest(list []span, minW, maxW int) (best span, found bool) {
	for _, s := range list {
		if w := s.width(); w >= minW && w <= maxW && (!found || w > best.width()) {
			best, found = s, true
		}
	}
	return
}

// trackRows finds the rows of the dark track, so that text, water and the
// progress meter inside a loosely drawn box are ignored.
func trackRows(f Frame) (span, bool) {
	on := make([]bool, f.H)
	for y := 0; y < f.H; y++ {
		n := 0
		for x := 0; x < f.W; x++ {
			if isTrack(f.rgb(x, y)) {
				n++
			}
		}
		on[y] = n*4 >= f.W
	}
	rows, ok := widest(spans(on, 0), 8, f.H)
	if ok && rows.width() >= 12 { // skip blurry edge rows
		rows.from += 2
		rows.to -= 2
	}
	return rows, ok
}

// Detect locates the fish line and the player bar.
func Detect(f Frame) Result {
	var res Result
	if f.W < 20 || f.H < 8 || len(f.Pix) < f.W*f.H*4 {
		return res
	}
	rows, ok := trackRows(f)
	if !ok {
		return res
	}
	h := rows.width()

	on := make([]bool, f.W)
	for x := 0; x < f.W; x++ {
		n := 0
		for y := rows.from; y <= rows.to; y++ {
			if isFish(f.rgb(x, y)) {
				n++
			}
		}
		on[x] = n*10 >= h*7
	}
	fish, hasFish := widest(spans(on, 0), 2, h)
	if hasFish {
		res.HasFish, res.FishX = true, fish.center()
	}

	margin := h / 8
	if margin < 3 {
		margin = 3
	}
	for x := 0; x < f.W; x++ {
		on[x] = false
		// The line's pale border must not be mistaken for part of the bar.
		if hasFish && x >= fish.from-margin && x <= fish.to+margin {
			continue
		}
		n := 0
		for y := rows.from; y <= rows.to; y++ {
			if isBar(f.rgb(x, y)) {
				n++
			}
		}
		on[x] = n*10 >= h*6
	}
	// The gap bridges the arrows and the fish line crossing the bar.
	if bar, ok := widest(spans(on, h*3/2), h, f.W); ok {
		res.HasBar, res.BarX = true, bar.center()
	}
	return res
}
