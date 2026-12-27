package main

import (
	"image"
	"image/png"
	"math"
	"math/rand"
	"os"
	"testing"
)

func load(t *testing.T, name string) image.Image {
	f, err := os.Open("/mnt/user-data/uploads/" + name)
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

func crop(img image.Image, r image.Rectangle) Frame {
	f := Frame{W: r.Dx(), H: r.Dy(), Pix: make([]byte, r.Dx()*r.Dy()*4)}
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			cr, cg, cb, _ := img.At(r.Min.X+x, r.Min.Y+y).RGBA()
			i := (y*f.W + x) * 4
			f.Pix[i], f.Pix[i+1], f.Pix[i+2] = byte(cb>>8), byte(cg>>8), byte(cr>>8)
		}
	}
	return f
}

func TestScreenshots(t *testing.T) {
	for _, c := range []struct {
		name      string
		bar, fish float64
		track     image.Rectangle
		hold      bool
	}{
		{"1796750262624_image.png", 210, 612, image.Rect(27, 184, 1192, 237), true},
		{"1796750275984_image.png", 836, 744, image.Rect(107, 206, 972, 245), false},
	} {
		img := load(t, c.name)
		rng := rand.New(rand.NewSource(1))
		boxes := []image.Rectangle{c.track, c.track.Inset(4), img.Bounds()}
		// Hand-drawn boxes: each edge loose or tight by a few pixels.
		for i := 0; i < 300; i++ {
			boxes = append(boxes, image.Rect(c.track.Min.X-rng.Intn(20), c.track.Min.Y-rng.Intn(45)+6,
				c.track.Max.X+rng.Intn(20), c.track.Max.Y+rng.Intn(60)-6).Intersect(img.Bounds()))
		}
		bad := 0
		for i, b := range boxes {
			r := Detect(crop(img, b))
			bx, fx := r.BarX+float64(b.Min.X), r.FishX+float64(b.Min.X)
			if i < 3 {
				t.Logf("%s box %v: ok=%v bar=%.0f fish=%.0f", c.name[:13], b, r.OK(), bx, fx)
			}
			var ctl Controller
			if !r.OK() || math.Abs(bx-c.bar) > 6 || math.Abs(fx-c.fish) > 4 || ctl.Step(r, 1, .12) != c.hold {
				bad++
				if bad < 4 {
					t.Logf("  fail box %v: %+v bar=%.0f fish=%.0f", b, r, bx, fx)
				}
			}
		}
		if bad > 0 {
			t.Errorf("%s: %d/%d boxes wrong", c.name, bad, len(boxes))
		}
	}
}

// synth draws a track with the bar and fish line anywhere, in measured colours.
func synth(barL, barW, fishC int, onFish bool) Frame {
	const W, H = 870, 39
	f := Frame{W: W, H: H, Pix: make([]byte, W*H*4)}
	set := func(x, y, r, g, b int) {
		if x >= 0 && x < W && y >= 0 && y < H {
			i := (y*W + x) * 4
			f.Pix[i], f.Pix[i+1], f.Pix[i+2] = byte(b), byte(g), byte(r)
		}
	}
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			set(x, y, 25, 27, 30)
			if x >= barL && x < barL+barW {
				if onFish {
					set(x, y, 240, 240, 241)
				} else {
					set(x, y, 94, 73, 64)
				}
			}
		}
	}
	arrow := func(tip, dir int) {
		for dx := 0; dx < 34; dx++ {
			half := 6
			if dx < 17 {
				half = dx
			}
			for y := H/2 - half; y <= H/2+half; y++ {
				set(tip+dir*dx, y, 128, 127, 133)
			}
		}
	}
	arrow(barL+6, 1)
	arrow(barL+barW-7, -1)
	for y := 0; y < H; y++ {
		for dx := -6; dx <= 6; dx++ {
			if dx < -3 || dx > 3 {
				set(fishC+dx, y, 147, 158, 168)
			} else {
				set(fishC+dx, y, 73, 82, 102)
			}
		}
	}
	return f
}

func TestSynthetic(t *testing.T) {
	n, bad, worst := 0, 0, 0.0
	for _, barW := range []int{120, 270, 400} {
		for barL := 0; barL <= 870-barW; barL += 7 {
			for fish := 8; fish < 862; fish += 3 {
				on := fish >= barL && fish < barL+barW
				r := Detect(synth(barL, barW, fish, on))
				n++
				truth := float64(barL) + float64(barW-1)/2
				d := math.Abs(r.BarX - truth)
				if !r.OK() || d > 12 || math.Abs(r.FishX-float64(fish)) > 1 {
					bad++
				} else if d > worst {
					worst = d
				}
			}
		}
	}
	t.Logf("%d positions, %d wrong, worst bar error %.1f px", n, bad, worst)
	if bad > 0 {
		t.Fail()
	}
}

func TestNothingOnScreen(t *testing.T) {
	f := Frame{W: 400, H: 40, Pix: make([]byte, 400*40*4)}
	for i := 0; i < len(f.Pix); i += 4 {
		f.Pix[i], f.Pix[i+1], f.Pix[i+2] = 110, 79, 0 // water
	}
	var c Controller
	if r := Detect(f); r.HasBar || r.HasFish || c.Step(r, 1, .12) {
		t.Fatal("clicked with no fishing bar")
	}
}

// Made-up physics: holding accelerates right, releasing accelerates left.
func TestSimulatedGame(t *testing.T) {
	for _, accel := range []float64{800, 1500, 3000} {
		for _, ahead := range []float64{0, .06, .12, .2, .3} {
			rng := rand.New(rand.NewSource(7))
			var c Controller
			pos, vel, fish, target := 135.0, 0.0, 600.0, 600.0
			inside, total, hold := 0, 0, false
			const dt = 0.001
			for i := 0; i < 120000; i++ {
				now := float64(i) * dt
				if i%1500 == 0 {
					target = 40 + rng.Float64()*790
				}
				fish += math.Max(-250*dt, math.Min(250*dt, target-fish))
				if i%16 == 0 {
					hold = c.Step(Result{true, true, pos, fish}, now, ahead)
				}
				if hold {
					vel += accel * dt
				} else {
					vel -= accel * dt
				}
				pos += vel * dt
				if pos < 135 {
					pos, vel = 135, 0
				}
				if pos > 735 {
					pos, vel = 735, 0
				}
				total++
				if math.Abs(pos-fish) <= 135 {
					inside++
				}
			}
			t.Logf("accel %4.0f anticipation %3.0f ms: fish inside bar %3.0f%%", accel, ahead*1000, 100*float64(inside)/float64(total))
		}
	}
}
