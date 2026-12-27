// Decides when to hold the mouse button.
package main

const (
	velocityWindow = 0.05 // seconds used to measure how fast the gap changes
	lostGrace      = 0.12 // seconds a missed detection is tolerated
)

type sample struct{ t, err float64 }

// Controller holds while the bar is, or is about to be, left of the fish.
type Controller struct {
	history  []sample
	lastSeen float64
	hold     bool
}

// Step takes the time in seconds and how far ahead to predict, in seconds.
func (c *Controller) Step(r Result, now, lookahead float64) bool {
	if !r.OK() {
		if len(c.history) == 0 || now-c.lastSeen > lostGrace {
			c.history = c.history[:0]
			c.hold = false
		}
		return c.hold
	}
	c.lastSeen = now
	e := r.FishX - r.BarX
	c.history = append(c.history, sample{now, e})
	// Keep one sample that is at least velocityWindow old.
	for len(c.history) > 2 && now-c.history[1].t >= velocityWindow {
		c.history = c.history[1:]
	}
	speed := 0.0
	if old := c.history[0]; now-old.t >= 0.015 {
		speed = (e - old.err) / (now - old.t)
	}
	c.hold = e+speed*lookahead > 0
	return c.hold
}
