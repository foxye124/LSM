// The fishing cycle: cast, wait for the "!", click it, play the bar, repeat.
package main

type phase int

const (
	phaseCast phase = iota // about to cast
	phaseBite              // line is out, watching for the "!"
	phaseHook              // clicked the "!", waiting for the bar
	phaseReel              // the bar minigame is on screen
)

// All in seconds.
const (
	startDelay  = 1.5  // before the first cast
	afterCatch  = 2.5  // before casting again after the minigame
	afterMiss   = 1.0  // before casting again if no minigame appeared
	markIgnore  = 1.0  // ignore the "!" area right after casting
	biteTimeout = 20.0 // no "!" for this long: click again
	hookTimeout = 4.0  // time allowed for the minigame to appear
	barGone     = 1.5  // bar missing this long: minigame is over
)

// Fisher keeps track of where in the cycle we are.
type Fisher struct {
	phase                 phase
	since, delay, lastBar float64
	armed                 bool // the "!" area has been seen without a mark
	marks, bars           int  // consecutive frames
}

// NewFisher starts with a cast after a short delay.
func NewFisher() *Fisher { return &Fisher{delay: startDelay} }

func (f *Fisher) enter(p phase, now float64) {
	f.phase, f.since, f.armed, f.marks, f.bars = p, now, false, 0, 0
}

// Step returns true when the mouse should be clicked once.
func (f *Fisher) Step(now float64, bar, mark bool) bool {
	if f.phase == phaseReel {
		if bar {
			f.lastBar = now
		} else if now-f.lastBar > barGone {
			f.enter(phaseCast, now)
			f.delay = afterCatch
		}
		return false
	}
	if bar {
		f.bars++
	} else {
		f.bars = 0
	}
	if (f.phase == phaseHook && bar) || f.bars >= 3 {
		f.enter(phaseReel, now)
		f.lastBar = now
		return false
	}
	switch f.phase {
	case phaseCast:
		if !bar && now-f.since >= f.delay {
			f.enter(phaseBite, now)
			return true
		}
	case phaseBite:
		if !mark {
			f.armed = f.armed || now-f.since >= markIgnore
			f.marks = 0
		} else if f.armed {
			f.marks++
		}
		if f.marks >= 2 {
			f.enter(phaseHook, now)
			return true
		}
		if now-f.since >= biteTimeout {
			f.enter(phaseBite, now)
			return true
		}
	case phaseHook:
		if now-f.since >= hookTimeout {
			f.enter(phaseCast, now)
			f.delay = afterMiss
		}
	}
	return false
}
