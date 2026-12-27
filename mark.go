// Finds the yellow "!" that appears when a fish bites.
package main

// Fill colour of the mark, about (240,170,10).
func isMarkYellow(r, g, b int) bool { return r >= 215 && g >= 145 && g <= 195 && b <= 50 }

// The mark has a near-black outline, about (20,16,28).
func isOutline(r, g, b int) bool { return r <= 60 && g <= 60 && b <= 70 }

type blob struct{ x1, y1, x2, y2, area int }

func (b blob) w() int      { return b.x2 - b.x1 + 1 }
func (b blob) h() int      { return b.y2 - b.y1 + 1 }
func (b blob) solid() bool { return b.area*100 >= b.w()*b.h()*55 }

// yellowBlobs returns the connected patches of mark-coloured pixels.
func yellowBlobs(f Frame) []blob {
	seen := make([]bool, f.W*f.H)
	var out []blob
	var todo []int
	visit := func(x, y int) {
		if x < 0 || y < 0 || x >= f.W || y >= f.H || seen[y*f.W+x] || !isMarkYellow(f.rgb(x, y)) {
			return
		}
		seen[y*f.W+x] = true
		todo = append(todo, y*f.W+x)
	}
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			visit(x, y)
			if len(todo) == 0 {
				continue
			}
			b := blob{x, y, x, y, 0}
			for len(todo) > 0 {
				i := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				px, py := i%f.W, i/f.W
				b.area++
				b.x1, b.x2 = min(b.x1, px), max(b.x2, px)
				b.y1, b.y2 = min(b.y1, py), max(b.y2, py)
				visit(px-1, py)
				visit(px+1, py)
				visit(px, py-1)
				visit(px, py+1)
			}
			if b.w() >= 3 && b.h() >= 3 {
				out = append(out, b)
			}
		}
	}
	return out
}

// The thin gap between stem and dot blurs when small, so it need only be dim.
func isDim(r, g, b int) bool { return r <= 150 && g <= 125 && b <= 90 }

// near reports a matching pixel within n steps of (x,y) in direction (dx,dy).
func near(f Frame, x, y, dx, dy, n int, match func(r, g, b int) bool) bool {
	for i := 0; i < n; i++ {
		x, y = x+dx, y+dy
		if x >= 0 && y >= 0 && x < f.W && y < f.H && match(f.rgb(x, y)) {
			return true
		}
	}
	return false
}

// HasMark looks for a tall yellow stem with a yellow dot right below it, both
// outlined in black, so other orange things on screen are not clicked.
func HasMark(f Frame) bool {
	if len(f.Pix) < f.W*f.H*4 {
		return false
	}
	blobs := yellowBlobs(f)
	for _, s := range blobs {
		w, h := s.w(), s.h()
		if w < 4 || h < 8 || h*10 < w*12 || h > w*3 || !s.solid() {
			continue
		}
		mid, reach := (s.y1+s.y2)/2, w/2+3
		if !near(f, s.x1, mid, -1, 0, reach, isOutline) || !near(f, s.x2, mid, 1, 0, reach, isOutline) {
			continue
		}
		for _, d := range blobs {
			gap := d.y1 - s.y2 - 1
			off := (d.x1 + d.x2) - (s.x1 + s.x2) // twice the centre offset
			if gap >= 0 && gap*2 <= h && max(off, -off)*10 <= w*8+20 &&
				d.w()*10 >= w*6 && d.w()*10 <= w*14 &&
				d.h()*10 >= d.w()*6 && d.h()*20 <= d.w()*27 &&
				d.h()*100 >= h*35 && d.h()*10 <= h*8 && d.solid() &&
				near(f, (s.x1+s.x2)/2, s.y2, 0, 1, gap+2, isDim) {
				return true
			}
		}
	}
	return false
}
