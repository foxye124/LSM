// Window, screen capture and mouse input (Windows only).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pPostQuitMessage  = user32.NewProc("PostQuitMessage")
	pShowWindow       = user32.NewProc("ShowWindow")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pSetWindowText    = user32.NewProc("SetWindowTextW")
	pSendMessage      = user32.NewProc("SendMessageW")
	pSetTimer         = user32.NewProc("SetTimer")
	pRegisterHotKey   = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	pLoadCursor       = user32.NewProc("LoadCursorW")
	pSetLayeredAttrs  = user32.NewProc("SetLayeredWindowAttributes")
	pSetCapture       = user32.NewProc("SetCapture")
	pReleaseCapture   = user32.NewProc("ReleaseCapture")
	pInvalidateRect   = user32.NewProc("InvalidateRect")
	pBeginPaint       = user32.NewProc("BeginPaint")
	pEndPaint         = user32.NewProc("EndPaint")
	pFillRect         = user32.NewProc("FillRect")
	pFrameRect        = user32.NewProc("FrameRect")
	pGetClientRect    = user32.NewProc("GetClientRect")
	pGetWindowRect    = user32.NewProc("GetWindowRect")
	pIsIconic         = user32.NewProc("IsIconic")
	pAdjustWindowRect = user32.NewProc("AdjustWindowRectEx")
	pGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pSetFocus         = user32.NewProc("SetFocus")
	pGetDC            = user32.NewProc("GetDC")
	pReleaseDC        = user32.NewProc("ReleaseDC")
	pSendInput        = user32.NewProc("SendInput")
	pGetCursorPos     = user32.NewProc("GetCursorPos")
	pGetForeground    = user32.NewProc("GetForegroundWindow")
	pSetDpiContext    = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetDpiAware      = user32.NewProc("SetProcessDPIAware")
	pCreateCompatDC   = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection = gdi32.NewProc("CreateDIBSection")
	pSelectObject     = gdi32.NewProc("SelectObject")
	pBitBlt           = gdi32.NewProc("BitBlt")
	pGdiFlush         = gdi32.NewProc("GdiFlush")
	pDeleteObject     = gdi32.NewProc("DeleteObject")
	pDeleteDC         = gdi32.NewProc("DeleteDC")
	pCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	pCreateFont       = gdi32.NewProc("CreateFontW")
	pSetWindowPos     = user32.NewProc("SetWindowPos")
	pGetWindowText    = user32.NewProc("GetWindowTextW")
	pIsDialogMessage  = user32.NewProc("IsDialogMessageW")
	pGetDeviceCaps    = gdi32.NewProc("GetDeviceCaps")
	pGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
	pMapVirtualKey    = user32.NewProc("MapVirtualKeyW")
	pDrawText         = user32.NewProc("DrawTextW")
	pLoadImage        = user32.NewProc("LoadImageW")
	pSetTextColor     = gdi32.NewProc("SetTextColor")
	pSetBkColor       = gdi32.NewProc("SetBkColor")
	pSetBkMode        = gdi32.NewProc("SetBkMode")
	pCreatePen        = gdi32.NewProc("CreatePen")
	pMoveToEx         = gdi32.NewProc("MoveToEx")
	pLineTo           = gdi32.NewProc("LineTo")
	pDwmSetAttribute  = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
)

const (
	wmDestroy        = 0x0002
	wmPaint          = 0x000F
	wmEraseBkgnd     = 0x0014
	wmSetFont        = 0x0030
	wmKeyDown        = 0x0100
	wmSysKeyDown     = 0x0104
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmRButtonDown    = 0x0204
	wmHotKey         = 0x0312
	wmDrawItem       = 0x002B
	wmCtlColorEdit   = 0x0133
	wmCtlColorStatic = 0x0138

	idSelect     = 101 // select the fishing bar
	idStartFish  = 102
	idLess       = 103
	idMore       = 104
	idMark       = 105
	idAuto       = 106
	idShow       = 107
	idTreeSel    = 109 // select the collecting bar
	idKey        = 110 // the key that collecting presses
	idLessLead   = 111
	idMoreLead   = 112
	idClashSel   = 113
	idStartColl  = 114
	idStartClash = 115
	idHotFish    = 116 // the three buttons that change a start key
	idHotColl    = 117
	idHotClash   = 118
	idLessClash  = 119
	idMoreClash  = 120
	idBarEdit    = 201 // 201-204: bar X, Y, W, H
	idMarkEdit   = 211 // 211-214: "!" X, Y, W, H
	idTreeEdit   = 221 // 221-224: collecting bar X, Y, W, H
	idClashEdit  = 231 // 231-234: clash dial X, Y, W, H

	// colours, 0x00BBGGRR
	colBg     = 0x00121212
	colPanel  = 0x00262626
	colPress  = 0x003A3A3A
	colBorder = 0x00505050
	colFocus  = 0x00909090
	colText   = 0x00ECECEC
	colMuted  = 0x00999999
	colEdit   = 0x001E1E1E
	colGreen  = 0x0043A02E
	colRed    = 0x003C3CC8
	colYellow = 0x0000C8FF
	colCyan   = 0x00FFDC00
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

type wndClassEx struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type message struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type paintStruct struct {
	Hdc                uintptr
	Erase              int32
	Paint              rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}

type bitmapInfo struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	SizeImage     uint32
	XPPM, YPPM    int32
	Used, Needed  uint32
	Colors        [4]byte
}

type mouseInput struct {
	Type             uint32
	_                uint32
	Dx, Dy           int32
	MouseData, Flags uint32
	Time             uint32
	_                uint32
	ExtraInfo        uintptr
}

type keyInput struct {
	Type      uint32
	_         uint32
	Vk, Scan  uint16
	Flags     uint32
	Time      uint32
	_         uint32
	ExtraInfo uintptr
	_         [8]byte
}

// drawItem is DRAWITEMSTRUCT: sent to the window when an owner-drawn button
// needs painting.
type drawItem struct {
	CtlType, CtlID, ItemID, ItemAction, ItemState uint32
	_                                             uint32
	Item, DC                                      uintptr
	Rc                                            rect
	ItemData                                      uintptr
}

type status struct{ text, detail string }

var shown status

var (
	settingsPath string // empty if Windows gives no settings folder

	chkAuto, chkShow   uintptr
	btnKey, lblLead    uintptr
	lblClash           uintptr
	btnStart, btnHot   [3]uintptr    // Start and start-key buttons: fishing, collecting, clash
	edits              [4][4]uintptr // typed X, Y, W, H; 0 = bar, 1 = "!", 2 = collecting, 3 = clash
	outlines           [4][4]uintptr // the strips drawn around each area
	outlineBrush       [4]uintptr    // red, green, yellow, cyan
	filling            bool          // set while the program writes into the boxes
	markArea, treeArea area
	clashArea          area
	haveMark, haveTree bool
	haveClash          bool
	selecting          int // which area the drag selection is for: 0 bar, 1 "!", 2 collecting, 3 clash
	keyIndex           int // the chosen entry of hitKeys
	treeLeadMs         atomic.Int64
	clashLeadMs        atomic.Int64
	running            int    // which mode is running: 0 none, 1 fishing, 2 collecting, 3 clash
	hotkeys            [3]int // the start keys, as Windows key codes
	capturing          = -1   // the start key being chosen, or -1

	checks = map[uintptr]bool{} // the check boxes and whether each is ticked
	muted  = map[uintptr]bool{} // labels drawn in grey

	brushBg, brushPanel, brushPress, brushBorder, brushFocus, brushEdit, brushGreen, brushRed uintptr
)

var (
	instance             uintptr
	mainWnd, overlayWnd  uintptr
	lblStatus, lblDetail uintptr
	lblAhead             uintptr
	scale                = 96

	selected    area
	haveArea    bool
	dragging    bool
	dragFrom    point
	dragTo      point
	stopBot     chan struct{}
	botDone     chan struct{}
	botStatus   atomic.Value
	lookaheadMs atomic.Int64
)

// textCache keeps text handed to Windows alive; only the window thread uses it.
var textCache = map[string]*uint16{}

func str(s string) uintptr {
	p := textCache[s]
	if p == nil {
		p, _ = syscall.UTF16PtrFromString(s)
		textCache[s] = p
	}
	return uintptr(unsafe.Pointer(p))
}

func setText(h uintptr, s string) {
	p, _ := syscall.UTF16PtrFromString(s)
	pSetWindowText.Call(h, uintptr(unsafe.Pointer(p)))
}

func px(v int) uintptr { return uintptr(v * scale / 96) }

// ---------------------------------------------------------------- bot

type grabber struct {
	screen, mem, bmp, old uintptr
	a                     area
	frame                 Frame
}

func newGrabber(a area) (*grabber, error) {
	g := &grabber{a: a}
	g.screen, _, _ = pGetDC.Call(0)
	g.mem, _, _ = pCreateCompatDC.Call(g.screen)
	bi := bitmapInfo{Size: 40, Width: int32(a.W), Height: int32(-a.H), Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	g.bmp, _, _ = pCreateDIBSection.Call(g.screen, uintptr(unsafe.Pointer(&bi)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if g.bmp == 0 || bits == nil {
		g.close()
		return nil, fmt.Errorf("cannot create capture buffer")
	}
	g.old, _, _ = pSelectObject.Call(g.mem, g.bmp)
	g.frame = Frame{W: a.W, H: a.H, Pix: unsafe.Slice((*byte)(bits), a.W*a.H*4)}
	return g, nil
}

func (g *grabber) grab() bool {
	const srcCopy = 0x00CC0020
	ok, _, _ := pBitBlt.Call(g.mem, 0, 0, uintptr(g.a.W), uintptr(g.a.H),
		g.screen, uintptr(g.a.X), uintptr(g.a.Y), srcCopy)
	pGdiFlush.Call()
	return ok != 0
}

func (g *grabber) close() {
	if g.old != 0 {
		pSelectObject.Call(g.mem, g.old)
	}
	if g.bmp != 0 {
		pDeleteObject.Call(g.bmp)
	}
	pDeleteDC.Call(g.mem)
	pReleaseDC.Call(0, g.screen)
}

func mouseButton(down bool) {
	in := mouseInput{Flags: 0x0004} // left up
	if down {
		in.Flags = 0x0002 // left down
	}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

// cursorOnBotWindow stops the bot from clicking its own buttons.
func cursorOnBotWindow() bool {
	if min, _, _ := pIsIconic.Call(mainWnd); min != 0 {
		return false
	}
	var p point
	var r rect
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	pGetWindowRect.Call(mainWnd, uintptr(unsafe.Pointer(&r)))
	return p.X >= r.Left && p.X < r.Right && p.Y >= r.Top && p.Y < r.Bottom
}

func runBot(a, mark area, auto bool, stop <-chan struct{}, done chan<- struct{}) {
	runtime.LockOSThread()
	defer close(done)
	g, err := newGrabber(a)
	if err != nil {
		botStatus.Store(status{"Error: " + err.Error(), ""})
		return
	}
	defer g.close()

	var mg *grabber // watches the "!" area in auto mode
	var fisher *Fisher
	if auto {
		if mg, err = newGrabber(mark); err != nil {
			botStatus.Store(status{"Error: " + err.Error(), ""})
			return
		}
		defer mg.close()
		fisher = NewFisher()
	}
	var gameWnd uintptr // the window the auto mode is allowed to click
	clock := 0.0        // auto mode time, frozen while paused
	last := time.Now()

	holding := false
	defer func() {
		if holding {
			mouseButton(false)
		}
	}()

	var ctl Controller
	start := time.Now()
	for {
		select {
		case <-stop:
			return
		default:
		}
		var res Result
		if g.grab() {
			res = Detect(g.frame)
		}
		ahead := float64(lookaheadMs.Load()) / 1000
		elapsed := time.Since(last).Seconds()
		last = time.Now()

		if auto {
			fg, _, _ := pGetForeground.Call()
			if gameWnd == 0 && fg != mainWnd {
				gameWnd = fg
			}
			pause := ""
			if cursorOnBotWindow() {
				pause = "Move the mouse over the water"
			} else if gameWnd != 0 && fg != gameWnd {
				pause = "Paused: switch back to the game"
			}
			if pause != "" {
				if holding {
					mouseButton(false)
					holding = false
				}
				ctl = Controller{}
				botStatus.Store(status{pause, ""})
				time.Sleep(50 * time.Millisecond)
				continue
			}
			clock += elapsed
			bite := fisher.phase == phaseBite && mg.grab() && HasMark(mg.frame)
			click := fisher.Step(clock, res.OK(), bite)

			var st status
			hold := false
			if fisher.phase == phaseReel {
				hold = ctl.Step(res, clock, ahead)
				st.text = "Reeling: released"
				if hold {
					st.text = "Reeling: holding"
				}
				if res.OK() {
					st.detail = fmt.Sprintf("bar %.0f   fish %.0f", res.BarX, res.FishX)
				}
			} else {
				ctl = Controller{}
				switch fisher.phase {
				case phaseCast:
					st.text = "Casting soon"
				case phaseBite:
					st.text = fmt.Sprintf("Waiting for the ! (%.0f s)", clock-fisher.since)
				case phaseHook:
					st.text = "Clicked, waiting for the bar"
				}
			}
			if hold != holding {
				mouseButton(hold)
				holding = hold
			}
			if click {
				mouseButton(true)
				time.Sleep(60 * time.Millisecond)
				mouseButton(false)
			}
			botStatus.Store(st)
			time.Sleep(8 * time.Millisecond)
			continue
		}
		hold := ctl.Step(res, time.Since(start).Seconds(), ahead)

		st := status{"Running: released", ""}
		switch {
		case !res.HasBar && !res.HasFish:
			st.text = "Running: waiting for the fishing bar"
		case !res.HasFish:
			st.text = "Running: can't see the fish line"
		case !res.HasBar:
			st.text = "Running: can't see your bar"
		}
		if res.OK() {
			st.detail = fmt.Sprintf("bar %.0f   fish %.0f", res.BarX, res.FishX)
		}
		if hold && cursorOnBotWindow() {
			hold = false
			st.text = "Move the mouse over the game"
		} else if hold {
			st.text = "Running: holding"
		}
		if hold != holding {
			mouseButton(hold)
			holding = hold
		}
		botStatus.Store(st)
		time.Sleep(8 * time.Millisecond)
	}
}

func stop() {
	if stopBot == nil {
		return
	}
	close(stopBot)
	<-botDone
	stopBot = nil
	running = 0
	for i, b := range btnStart {
		setButton(b, "Start "+modeNames[i])
	}
	setText(lblStatus, "Stopped")
	setText(lblDetail, "")
}

// ---------------------------------------------------------------- collecting (trees and plants)

type hitKey struct {
	name  string
	vk    uint16
	click bool
}

var hitKeys = []hitKey{
	{"E", 'E', false}, {"F", 'F', false}, {"R", 'R', false}, {"Q", 'Q', false},
	{"Space", 0x20, false}, {"Left click", 0, true},
}

func hitKeyIndex(name string) int {
	for i, k := range hitKeys {
		if k.name == name {
			return i
		}
	}
	return 0
}

func keyEvent(vk uint16, up bool) {
	scan, _, _ := pMapVirtualKey.Call(uintptr(vk), 0) // virtual key to scan code
	in := keyInput{Type: 1, Vk: vk, Scan: uint16(scan)}
	if up {
		in.Flags = 0x0002 // key up
	}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

// pressHit taps the chosen key (or the left button) once.
func pressHit(k hitKey) {
	if k.click {
		mouseButton(true)
	} else {
		keyEvent(k.vk, false)
	}
	time.Sleep(50 * time.Millisecond)
	if k.click {
		mouseButton(false)
	} else {
		keyEvent(k.vk, true)
	}
}

func runTree(a area, key hitKey, stop <-chan struct{}, done chan<- struct{}) {
	runtime.LockOSThread()
	defer close(done)
	g, err := newGrabber(a)
	if err != nil {
		botStatus.Store(status{"Error: " + err.Error(), ""})
		return
	}
	defer g.close()

	ctl := NewTreeController()
	var gameWnd uintptr // the window that is allowed to receive the key
	var lastPress time.Time
	var lastStatus status
	hits := 0
	start := time.Now()
	for {
		select {
		case <-stop:
			return
		default:
		}
		fg, _, _ := pGetForeground.Call()
		if gameWnd == 0 && fg != mainWnd {
			gameWnd = fg
		}
		pause := ""
		switch {
		case gameWnd == 0:
			pause = "Click on the game window first"
		case fg != gameWnd:
			pause = "Paused: switch back to the game"
		case key.click && cursorOnBotWindow():
			pause = "Move the mouse over the game"
		}
		if pause != "" {
			ctl = NewTreeController()
			botStatus.Store(status{pause, fmt.Sprintf("hits %d", hits)})
			time.Sleep(50 * time.Millisecond)
			continue
		}

		var res TreeResult
		if g.grab() {
			res = DetectTree(g.frame)
		}
		lead := float64(treeLeadMs.Load()) / 1000
		press := ctl.Step(res, time.Since(start).Seconds(), lead)

		st := status{detail: fmt.Sprintf("hits %d", hits)}
		switch {
		case !res.HasZone:
			st.text = "Collecting: waiting for the bar"
		case !res.HasMarker:
			st.text = "Collecting: waiting for the marker"
		default:
			st.text = "Collecting: watching the marker"
			st.detail = fmt.Sprintf("hits %d   marker %.0f   target %.0f", hits, res.MarkerX, ctl.geo.Target())
		}
		if press {
			pressHit(key)
			hits++
			lastPress = time.Now()
			st.detail = fmt.Sprintf("hits %d", hits)
		}
		if time.Since(lastPress) < 500*time.Millisecond {
			st.text = "Collecting: pressed " + key.name
		}
		if st != lastStatus {
			botStatus.Store(st)
			lastStatus = st
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// ---------------------------------------------------------------- clash

// runClash watches the dial and clicks once for every arc.
func runClash(a area, stop <-chan struct{}, done chan<- struct{}) {
	runtime.LockOSThread()
	defer close(done)
	g, err := newGrabber(a)
	if err != nil {
		botStatus.Store(status{"Error: " + err.Error(), ""})
		return
	}
	defer g.close()

	var tr ClashTracker
	ctl := NewClashController()
	var gameWnd uintptr // the window that is allowed to receive the clicks
	var lastStatus status
	down := false // the mouse button is held for a moment per click
	var releaseAt float64
	defer func() {
		if down {
			mouseButton(false)
		}
	}()
	clicks := 0
	lastClick := -10.0
	start := time.Now()
	for {
		select {
		case <-stop:
			return
		default:
		}
		now := time.Since(start).Seconds()
		if down && now >= releaseAt {
			mouseButton(false)
			down = false
		}
		fg, _, _ := pGetForeground.Call()
		if gameWnd == 0 && fg != mainWnd {
			gameWnd = fg
		}
		pause := ""
		switch {
		case gameWnd == 0:
			pause = "Click on the game window first"
		case fg != gameWnd:
			pause = "Paused: switch back to the game"
		case cursorOnBotWindow():
			pause = "Move the mouse over the game"
		}
		if pause != "" {
			if down {
				mouseButton(false)
				down = false
			}
			tr, ctl = ClashTracker{}, NewClashController()
			botStatus.Store(status{pause, fmt.Sprintf("clicks %d", clicks)})
			time.Sleep(50 * time.Millisecond)
			continue
		}

		var res ClashResult
		if g.grab() {
			res = tr.Detect(g.frame, now)
		}
		lead := float64(clashLeadMs.Load()) / 1000
		if ctl.Step(res, now, lead) && !down {
			mouseButton(true)
			down, releaseAt = true, now+0.03
			clicks++
			lastClick = now
		}

		st := status{detail: fmt.Sprintf("clicks %d", clicks)}
		switch {
		case !res.HasRing:
			st.text = "Clash: waiting for the dial"
		case !res.HasArc:
			st.text = "Clash: waiting for the next arc"
		default:
			st.text = "Clash: watching the needle"
		}
		if now-lastClick < 0.5 {
			st.text = "Clash: clicked"
		}
		if st != lastStatus {
			botStatus.Store(st)
			lastStatus = st
		}
		time.Sleep(time.Millisecond)
	}
}

// ---------------------------------------------------------------- starting

var modeNames = [3]string{"Fishing", "Collecting", "Clash"}

// The boxes drawn on screen: red = fishing bar, green = !, yellow = collecting, cyan = clash.
var outlineClasses = []string{"AutoFisherRed", "AutoFisherGreen", "AutoFisherYellow", "AutoFisherCyan"}

// startMode starts a mode (1 fishing, 2 collecting, 3 clash). If it is
// already running it stops; if another mode is running it switches to this one.
func startMode(m int) {
	if overlayWnd != 0 || capturing >= 0 {
		return
	}
	if stopBot != nil {
		was := running
		stop()
		if was == m {
			return
		}
	}
	auto := checked(chkAuto)
	switch {
	case m == 1 && !haveArea:
		setText(lblStatus, "Select the fishing bar area first")
		return
	case m == 1 && auto && !haveMark:
		setText(lblStatus, "Select the ! area first, or untick Auto")
		return
	case m == 2 && !haveTree:
		setText(lblStatus, "Select the collecting bar area first")
		return
	case m == 3 && !haveClash:
		setText(lblStatus, "Select the clash dial area first")
		return
	}
	setChecked(chkShow, false) // the outlines must not be in the pictures
	updateOutlines()
	stopBot, botDone = make(chan struct{}), make(chan struct{})
	running = m
	botStatus.Store(status{"Running", ""})
	shown = status{}
	setButton(btnStart[m-1], "Stop "+modeNames[m-1])
	switch m {
	case 1:
		go runBot(selected, markArea, auto, stopBot, botDone)
	case 2:
		go runTree(treeArea, hitKeys[keyIndex], stopBot, botDone)
	case 3:
		go runClash(clashArea, stopBot, botDone)
	}
}

// ---------------------------------------------------------------- start keys

func keyLabel(i int) string { return hotkeyName(hotkeys[i]) }

func showHot(i int) {
	if capturing == i {
		setButton(btnHot[i], "Press a key...")
		return
	}
	setButton(btnHot[i], "Key: "+keyLabel(i))
}

// registerHotkeys (re)registers the three start keys. They work while the game
// has the focus. A key that another program already owns is reported.
func registerHotkeys() {
	var taken []string
	for i, vk := range hotkeys {
		pUnregisterHotKey.Call(mainWnd, uintptr(i+1))
		if ok, _, _ := pRegisterHotKey.Call(mainWnd, uintptr(i+1), 0x4000, uintptr(vk)); ok == 0 { // 0x4000: no repeat
			taken = append(taken, keyLabel(i))
		}
	}
	if len(taken) > 0 {
		setText(lblStatus, "Taken by another app: "+strings.Join(taken, ", ")+". Use the buttons or pick other keys")
	}
}

// beginCapture waits for the next key press and makes it the start key of
// mode i. The start keys are switched off meanwhile, so that pressing the
// current one again is read as a choice and does not start anything.
func beginCapture(i int) {
	if overlayWnd != 0 {
		return
	}
	if capturing == i {
		endCapture("")
		return
	}
	stop()
	capturing = i
	for j := range hotkeys {
		pUnregisterHotKey.Call(mainWnd, uintptr(j+1))
	}
	for j := range btnHot {
		showHot(j)
	}
	pSetFocus.Call(btnHot[i])
	setText(lblStatus, "Press the new key for "+modeNames[i]+" (Esc to cancel)")
	setText(lblDetail, "")
}

// endCapture leaves the key-choosing mode and switches the start keys back on.
func endCapture(message string) {
	if capturing < 0 {
		return
	}
	capturing = -1
	for j := range btnHot {
		showHot(j)
	}
	registerHotkeys()
	if message != "" {
		setText(lblStatus, message)
	} else {
		setText(lblStatus, "Idle")
	}
}

// captureKey handles a key press while a start key is being chosen.
func captureKey(vk int) {
	switch vk {
	case 0x10, 0x11, 0x12, 0x5B, 0x5C: // Shift, Ctrl, Alt, Windows: ignore, so Alt+Tab still works
		return
	case 0x1B:
		endCapture("")
		return
	}
	if hotkeyName(vk) == "" {
		setText(lblStatus, "Can't use that key. Try F1-F12, Insert, Home, End or the number pad")
		return
	}
	for j, other := range hotkeys {
		if j != capturing && other == vk {
			setText(lblStatus, hotkeyName(vk)+" already starts "+modeNames[j]+". Press another key")
			return
		}
	}
	i := capturing
	hotkeys[i] = vk
	endCapture(hotkeyName(vk) + " now starts " + modeNames[i])
	persist()
}

// ---------------------------------------------------------------- windows

func mouseAt(lp uintptr) point {
	return point{int32(int16(lp & 0xFFFF)), int32(int16(lp >> 16 & 0xFFFF))}
}

func dragRect() rect {
	r := rect{dragFrom.X, dragFrom.Y, dragTo.X, dragTo.Y}
	if r.Left > r.Right {
		r.Left, r.Right = r.Right, r.Left
	}
	if r.Top > r.Bottom {
		r.Top, r.Bottom = r.Bottom, r.Top
	}
	return r
}

func metric(i int) int {
	v, _, _ := pGetSystemMetrics.Call(uintptr(i))
	return int(int32(v))
}

func openSelector(which int) {
	if overlayWnd != 0 {
		return
	}
	endCapture("")
	selecting = which
	stop()
	for _, side := range outlines {
		for _, h := range side {
			pShowWindow.Call(h, 0)
		}
	}
	pShowWindow.Call(mainWnd, 0) // hide
	dragging = false
	dragFrom, dragTo = point{}, point{}
	x, y, w, h := metric(76), metric(77), metric(78), metric(79) // all monitors
	const exStyle = 0x00080000 | 0x00000008 | 0x00000080         // layered, topmost, tool
	overlayWnd, _, _ = pCreateWindowEx.Call(exStyle, str("AutoFisherSelect"), str(""),
		0x80000000|0x10000000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instance, 0)
	if overlayWnd == 0 {
		pShowWindow.Call(mainWnd, 5)
		return
	}
	pSetLayeredAttrs.Call(overlayWnd, 0, 110, 2)
	pSetForeground.Call(overlayWnd)
	pSetFocus.Call(overlayWnd)
}

func overlayProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case wmLButtonDown:
		dragging = true
		dragFrom, dragTo = mouseAt(lp), mouseAt(lp)
		pSetCapture.Call(hwnd)
		return 0
	case wmMouseMove:
		if dragging {
			dragTo = mouseAt(lp)
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonUp:
		if !dragging {
			return 0
		}
		dragging = false
		dragTo = mouseAt(lp)
		pReleaseCapture.Call()
		r := dragRect()
		w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
		var o rect
		pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&o)))
		box := area{int(o.Left + r.Left), int(o.Top + r.Top), w, h}
		switch {
		case selecting == 1 && w > 20 && h > 20:
			markArea, haveMark = box, true
			fillBoxes(1, box)
			setChecked(chkAuto, true)
			setText(lblStatus, "Mouse over the water, press "+keyLabel(0))
		case selecting == 2 && w > 60 && h > 8:
			treeArea, haveTree = box, true
			fillBoxes(2, box)
			setText(lblStatus, "Collecting bar area saved")
		case selecting == 3 && w > 40 && h > 40:
			clashArea, haveClash = box, true
			fillBoxes(3, box)
			setText(lblStatus, "Clash dial area saved")
		case selecting == 0 && w > 40 && h > 10:
			selected, haveArea = box, true
			fillBoxes(0, box)
			setText(lblStatus, "Bar area saved")
		}
		persist()
		pDestroyWindow.Call(hwnd)
		return 0
	case wmRButtonDown:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmKeyDown:
		if wp == 0x1B { // Esc
			pDestroyWindow.Call(hwnd)
		}
		return 0
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps paintStruct
		dc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		var all rect
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&all)))
		black, _, _ := pCreateSolidBrush.Call(0)
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&all)), black)
		if dragging {
			r := dragRect()
			for i := 0; i < 3; i++ {
				pFrameRect.Call(dc, uintptr(unsafe.Pointer(&r)), outlineBrush[selecting])
				r = rect{r.Left - 1, r.Top - 1, r.Right + 1, r.Bottom + 1}
			}
		}
		pDeleteObject.Call(black)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmDestroy: // every way of closing brings the main window back
		overlayWnd = 0
		pShowWindow.Call(mainWnd, 5)
		updateOutlines() // after the window that owns them is back
		pSetForeground.Call(mainWnd)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

// ---------------------------------------------------------------- dark theme

func newBrush(color uintptr) uintptr {
	b, _, _ := pCreateSolidBrush.Call(color)
	return b
}

func setupBrushes() {
	brushBg, brushPanel, brushPress = newBrush(colBg), newBrush(colPanel), newBrush(colPress)
	brushBorder, brushFocus, brushEdit = newBrush(colBorder), newBrush(colFocus), newBrush(colEdit)
	brushGreen, brushRed = newBrush(colGreen), newBrush(colRed)
	outlineBrush = [4]uintptr{newBrush(0x0000FF), newBrush(0x00FF00), newBrush(colYellow), newBrush(colCyan)}
}

// Check boxes are owner-drawn buttons, so their state is kept here.
func checked(h uintptr) bool { return checks[h] }

func setChecked(h uintptr, on bool) {
	checks[h] = on
	pInvalidateRect.Call(h, 0, 1)
}

func toggleCheck(h uintptr) { setChecked(h, !checks[h]) }

// setButton changes a button's text and repaints it.
func setButton(h uintptr, text string) {
	setText(h, text)
	pInvalidateRect.Call(h, 0, 1)
}

func getText(h uintptr) string {
	var buf [128]uint16
	pGetWindowText.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:])
}

func drawText(dc uintptr, text string, rc rect, flags uintptr) {
	p, _ := syscall.UTF16PtrFromString(text)
	pDrawText.Call(dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), flags)
}

// startIndex says which Start button a window is (0 fishing, 1 collecting,
// 2 clash), or -1 if it is not one.
func startIndex(h uintptr) int {
	for i, b := range btnStart {
		if b == h {
			return i
		}
	}
	return -1
}

// drawButton paints a push button or check box in the dark theme.
func drawButton(d *drawItem) {
	dc, rc := d.DC, d.Rc
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&rc)), brushBg)
	pressed, focused := d.ItemState&0x0001 != 0, d.ItemState&0x0010 != 0
	if f, _, _ := pSendMessage.Call(d.Item, 0x0031, 0, 0); f != 0 { // WM_GETFONT
		old, _, _ := pSelectObject.Call(dc, f)
		defer pSelectObject.Call(dc, old)
	}
	pSetBkMode.Call(dc, 1) // transparent
	pSetTextColor.Call(dc, colText)
	text := getText(d.Item)

	if _, isCheck := checks[d.Item]; isCheck {
		size := int32(16 * scale / 96)
		top := rc.Top + (rc.Bottom-rc.Top-size)/2
		box := rect{rc.Left + 2, top, rc.Left + 2 + size, top + size}
		fill := brushEdit
		if checks[d.Item] {
			fill = brushGreen
		}
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&box)), fill)
		border := brushBorder
		if focused {
			border = brushFocus
		}
		pFrameRect.Call(dc, uintptr(unsafe.Pointer(&box)), border)
		if checks[d.Item] {
			pen, _, _ := pCreatePen.Call(0, uintptr(max(2, 2*scale/96)), 0xFFFFFF)
			old, _, _ := pSelectObject.Call(dc, pen)
			x, y := int(box.Left), int(box.Top)
			sz := int(size)
			pMoveToEx.Call(dc, uintptr(x+sz*3/16), uintptr(y+sz*8/16), 0)
			pLineTo.Call(dc, uintptr(x+sz*7/16), uintptr(y+sz*12/16))
			pLineTo.Call(dc, uintptr(x+sz*13/16), uintptr(y+sz*4/16))
			pSelectObject.Call(dc, old)
			pDeleteObject.Call(pen)
		}
		rc.Left = box.Right + int32(8*scale/96)
		drawText(dc, text, rc, 0x0024) // left, vertically centred, one line
		return
	}

	fill := brushPanel
	switch i := startIndex(d.Item); {
	case i >= 0 && running == i+1:
		fill = brushRed
	case i >= 0:
		fill = brushGreen
	case capturing >= 0 && d.Item == btnHot[capturing]:
		fill = brushFocus // waiting for a key
	case pressed:
		fill = brushPress
	}
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&rc)), fill)
	border := brushBorder
	if focused {
		border = brushFocus
	}
	pFrameRect.Call(dc, uintptr(unsafe.Pointer(&rc)), border)
	if pressed {
		rc.Top++ // a small nudge, so a click feels like a click
	}
	drawText(dc, text, rc, 0x0025) // centred both ways, one line
}

// ---------------------------------------------------------------- areas

func screenArea() area { return area{metric(76), metric(77), metric(78), metric(79)} }

// updateOutlines draws (or hides) the boxes around the selected areas.
func updateOutlines() {
	show := checked(chkShow) && overlayWnd == 0
	boxes := [4]area{selected, markArea, treeArea, clashArea}
	have := [4]bool{haveArea, haveMark, haveTree, haveClash}
	for i := range outlines {
		strips := boxes[i].outline(max(2, 3*scale/96))
		for j, h := range outlines[i] {
			if show && have[i] {
				b := strips[j]
				// topmost, without taking the keyboard away from the number boxes
				pSetWindowPos.Call(h, ^uintptr(0), uintptr(b.X), uintptr(b.Y),
					uintptr(b.W), uintptr(b.H), 0x0010|0x0040)
			} else {
				pShowWindow.Call(h, 0)
			}
		}
	}
}

// fillBoxes writes an area into its X, Y, W, H boxes.
func fillBoxes(i int, a area) {
	filling = true
	for j, v := range [4]int{a.X, a.Y, a.W, a.H} {
		setText(edits[i][j], strconv.Itoa(v))
	}
	filling = false
}

// typed applies the numbers as soon as all four make a usable box.
func typed(i int) {
	stop()
	var text [4]string
	for j := range text {
		text[j] = getText(edits[i][j])
	}
	minW, minH, name := 40, 10, "Bar"
	switch i {
	case 1:
		minW, minH, name = 20, 20, "!"
	case 2:
		minW, minH, name = 60, 8, "Collecting bar"
	case 3:
		minW, minH, name = 40, 40, "Clash dial"
	}
	box, problem := parseArea(text, screenArea(), minW, minH)
	if problem != "" {
		setText(lblStatus, problem)
		return
	}
	switch i {
	case 0:
		selected, haveArea = box, true
	case 1:
		if !haveMark {
			setChecked(chkAuto, true)
		}
		markArea, haveMark = box, true
	case 2:
		treeArea, haveTree = box, true
	case 3:
		clashArea, haveClash = box, true
	}
	setChecked(chkShow, true)
	updateOutlines()
	setText(lblStatus, name+" area updated")
	persist()
}

// persist saves the areas and options after every change.
func persist() {
	if settingsPath == "" {
		return
	}
	s := settings{
		Auto: checked(chkAuto), AnticipationMs: int(lookaheadMs.Load()),
		TreeLeadMs: int(treeLeadMs.Load()), HitKey: hitKeys[keyIndex].name,
		ClashLeadMs: int(clashLeadMs.Load()),
		FishKey:     hotkeys[0], CollectKey: hotkeys[1], ClashKey: hotkeys[2],
	}
	if haveArea {
		s.Bar = selected
	}
	if haveMark {
		s.Mark = markArea
	}
	if haveTree {
		s.Tree = treeArea
	}
	if haveClash {
		s.Clash = clashArea
	}
	if saveSettings(settingsPath, s) != nil {
		setText(lblStatus, "Could not save your settings")
	}
}

// restore applies what was saved last time. Areas that no longer fit on the
// screen (for example after unplugging a monitor) are dropped.
func restore() {
	s := defaultSettings()
	if dir, err := os.UserConfigDir(); err == nil {
		// The folder keeps its old name, so earlier saved areas still load.
		settingsPath = filepath.Join(dir, "AutoFisher", "settings.json")
		s = loadSettings(settingsPath)
	}
	lookaheadMs.Store(int64(s.AnticipationMs))
	treeLeadMs.Store(int64(s.TreeLeadMs))
	clashLeadMs.Store(int64(s.ClashLeadMs))
	hotkeys = [3]int{s.FishKey, s.CollectKey, s.ClashKey}
	keyIndex = hitKeyIndex(s.HitKey)
	screen := screenArea()
	if s.Bar.usable(screen, 40, 10) {
		selected, haveArea = s.Bar, true
		fillBoxes(0, selected)
		setText(lblStatus, "Saved areas loaded")
	}
	if s.Mark.usable(screen, 20, 20) {
		markArea, haveMark = s.Mark, true
		fillBoxes(1, markArea)
	}
	if s.Tree.usable(screen, 60, 8) {
		treeArea, haveTree = s.Tree, true
		fillBoxes(2, treeArea)
	}
	if s.Clash.usable(screen, 40, 40) {
		clashArea, haveClash = s.Clash, true
		fillBoxes(3, clashArea)
	}
	if s.Auto && haveMark {
		setChecked(chkAuto, true)
	}
}

func showLookahead() {
	setText(lblAhead, fmt.Sprintf("Fishing anticipation: %d ms", lookaheadMs.Load()))
}

func showLead() {
	setText(lblLead, fmt.Sprintf("Collecting timing: %d ms", treeLeadMs.Load()))
}

func showClashLead() {
	setText(lblClash, fmt.Sprintf("Clash timing: %d ms", clashLeadMs.Load()))
}

func showKey() {
	setButton(btnKey, "Collecting hit key: "+hitKeys[keyIndex].name+"   (click to change)")
}

// adjust moves a setting by delta within [0, limit], then saves it.
func adjust(v *atomic.Int64, delta, limit int64, show func()) {
	if n := v.Load() + delta; n >= 0 && n <= limit {
		v.Store(n)
		show()
		persist()
	}
}

func mainProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case wmDrawItem:
		drawButton((*drawItem)(*(*unsafe.Pointer)(unsafe.Pointer(&lp))))
		return 1
	case wmCtlColorStatic, wmCtlColorEdit:
		text, back, brush := uintptr(colText), uintptr(colBg), brushBg
		if muted[lp] {
			text = colMuted
		}
		if msg == wmCtlColorEdit {
			back, brush = colEdit, brushEdit
		}
		pSetTextColor.Call(wp, text)
		pSetBkColor.Call(wp, back)
		return brush
	case wmCommand:
		id, code := int(wp&0xFFFF), wp>>16&0xFFFF
		if capturing >= 0 && id != idHotFish+capturing {
			endCapture("") // anything else that is clicked ends the key choice
		}
		if id >= idBarEdit && id < idClashEdit+4 {
			if code == 0x0300 && !filling { // EN_CHANGE
				typed((id - idBarEdit) / (idMarkEdit - idBarEdit))
			}
			return 0
		}
		switch id {
		case idSelect:
			openSelector(0)
		case idMark:
			openSelector(1)
		case idTreeSel:
			openSelector(2)
		case idClashSel:
			openSelector(3)
		case idAuto:
			toggleCheck(lp)
			stop()
			persist()
		case idShow:
			toggleCheck(lp)
			stop()
			updateOutlines()
		case idKey:
			stop()
			keyIndex = (keyIndex + 1) % len(hitKeys)
			showKey()
			persist()
		case idStartFish:
			startMode(1)
		case idStartColl:
			startMode(2)
		case idStartClash:
			startMode(3)
		case idHotFish, idHotColl, idHotClash:
			beginCapture(id - idHotFish)
		case idLess:
			adjust(&lookaheadMs, -20, 400, showLookahead)
		case idMore:
			adjust(&lookaheadMs, 20, 400, showLookahead)
		case idLessLead:
			adjust(&treeLeadMs, -10, 300, showLead)
		case idMoreLead:
			adjust(&treeLeadMs, 10, 300, showLead)
		case idLessClash:
			adjust(&clashLeadMs, -5, 300, showClashLead)
		case idMoreClash:
			adjust(&clashLeadMs, 5, 300, showClashLead)
		}
		return 0
	case wmHotKey:
		if wp >= 1 && wp <= 3 {
			startMode(int(wp))
		}
		return 0
	case wmTimer:
		if stopBot != nil {
			if st, ok := botStatus.Load().(status); ok && st != shown {
				shown = st
				setText(lblStatus, st.text)
				setText(lblDetail, st.detail)
			}
		}
		return 0
	case wmDestroy:
		stop()
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func registerClass(name string, proc uintptr, cursorID int, background, icon, iconSmall uintptr) {
	cursor, _, _ := pLoadCursor.Call(0, uintptr(cursorID))
	cn, _ := syscall.UTF16PtrFromString(name)
	wc := wndClassEx{WndProc: proc, Instance: instance, Icon: icon, Cursor: cursor,
		Background: background, ClassName: cn, IconSm: iconSmall}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
}

// loadIcon takes the sword from the exe's resources (icon number 1).
func loadIcon(size int) uintptr {
	h, _, _ := pLoadImage.Call(instance, 1, 1, uintptr(size), uintptr(size), 0)
	return h
}

func font(size, weight int) uintptr {
	height := -(size * scale / 96)
	f, _, _ := pCreateFont.Call(uintptr(height), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1, 0, 0, 5, 0, str("Segoe UI"))
	return f
}

func child(class, text string, style, x, y, w, h, id int, f uintptr) uintptr {
	c, _, _ := pCreateWindowEx.Call(0, str(class), str(text),
		uintptr(0x40000000|0x10000000|style), px(x), px(y), px(w), px(h),
		mainWnd, uintptr(id), instance, 0)
	pSendMessage.Call(c, wmSetFont, f, 1)
	return c
}

func init() { runtime.LockOSThread() } // the window must stay on one thread

func main() {
	// Use real screen pixels, so the selected box matches what is captured.
	if pSetDpiContext.Find() == nil {
		pSetDpiContext.Call(^uintptr(3)) // per-monitor aware v2 (-4)
	} else {
		pSetDpiAware.Call()
	}
	dc, _, _ := pGetDC.Call(0)
	if d, _, _ := pGetDeviceCaps.Call(dc, 88); d != 0 {
		scale = int(d)
	}
	pReleaseDC.Call(0, dc)
	instance, _, _ = pGetModuleHandle.Call(0)
	setupBrushes()

	registerClass("AutoFisherMain", syscall.NewCallback(mainProc), 32512, brushBg,
		loadIcon(metric(11)), loadIcon(metric(49))) // SM_CXICON, SM_CXSMICON
	registerClass("AutoFisherSelect", syscall.NewCallback(overlayProc), 32515, 0, 0, 0)
	plain := syscall.NewCallback(func(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
		r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
		return r
	})
	for i, class := range outlineClasses {
		registerClass(class, plain, 32512, outlineBrush[i], 0, 0)
	}

	const width, height = 400, 592
	const style = 0x00C00000 | 0x00080000 | 0x00020000 // caption, menu, minimise
	size := rect{0, 0, int32(px(width)), int32(px(height))}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&size)), style, 0, 8)
	mainWnd, _, _ = pCreateWindowEx.Call(8, str("AutoFisherMain"), str("LSM"), style,
		px(40), px(40), uintptr(size.Right-size.Left), uintptr(size.Bottom-size.Top),
		0, 0, instance, 0)
	if mainWnd == 0 {
		return
	}
	if pDwmSetAttribute.Find() == nil { // dark title bar (20 on newer Windows 10 and 11, 19 on older)
		on := int32(1)
		pDwmSetAttribute.Call(mainWnd, 20, uintptr(unsafe.Pointer(&on)), 4)
		pDwmSetAttribute.Call(mainWnd, 19, uintptr(unsafe.Pointer(&on)), 4)
	}

	normal, title, small, tiny := font(13, 400), font(18, 700), font(11, 700), font(12, 400)
	const center, tabStop, ownerDraw = 1, 0x00010000, 0x0B
	const left, full = 16, 368 // the left edge and the width of the content
	check := func(text string, x, y, w, id int) uintptr {
		c := child("BUTTON", text, ownerDraw|tabStop, x, y, w, 22, id, normal)
		checks[c] = false
		return c
	}
	section := func(text string, y int) {
		muted[child("STATIC", text, center, 0, y, width, 18, 0, small)] = true
	}
	// a select button with its X, Y, W, H number boxes beside it
	selectRow := func(text string, i, y, btnID, editID int) {
		child("BUTTON", text, ownerDraw|tabStop, left, y, 134, 24, btnID, normal)
		for j, name := range []string{"X", "Y", "W", "H"} {
			x := 158 + j*60
			child("STATIC", name, 0, x, y+3, 13, 20, 0, normal)
			const border, centred, scroll = 0x00800000, 1, 0x80
			e := child("EDIT", "", border|tabStop|centred|scroll, x+14, y+1, 44, 22, editID+j, normal)
			pSendMessage.Call(e, 0x00C5, 6, 0) // at most 6 characters
			edits[i][j] = e
		}
	}
	// a setting with - and + buttons
	slider := func(y, idLess, idMore int) uintptr {
		l := child("STATIC", "", 0, left, y+4, 260, 20, 0, normal)
		child("BUTTON", "-", ownerDraw|tabStop, 300, y, 40, 26, idLess, normal)
		child("BUTTON", "+", ownerDraw|tabStop, 344, y, 40, 26, idMore, normal)
		return l
	}
	// a Start button with the button that changes its key
	startRow := func(i, y, startID, hotID int) {
		btnStart[i] = child("BUTTON", "Start "+modeNames[i], ownerDraw|tabStop, left, y, 262, 30, startID, normal)
		btnHot[i] = child("BUTTON", "", ownerDraw|tabStop, 284, y, 100, 30, hotID, normal)
	}

	filling = true
	child("STATIC", "LSM", center, 0, 6, width, 28, 0, title)

	section("FISHING", 38)
	selectRow("Select Fish Bar", 0, 58, idSelect, idBarEdit)
	selectRow("Select ! Area", 1, 88, idMark, idMarkEdit)
	chkAuto = check("Auto cast and click the !", left, 118, full, idAuto)
	lblAhead = slider(144, idLess, idMore)
	startRow(0, 178, idStartFish, idHotFish)

	section("COLLECTING (TREES, PLANTS)", 220)
	selectRow("Select Collect Bar", 2, 240, idTreeSel, idTreeEdit)
	btnKey = child("BUTTON", "", ownerDraw|tabStop, left, 270, full, 26, idKey, normal)
	lblLead = slider(300, idLessLead, idMoreLead)
	startRow(1, 334, idStartColl, idHotColl)

	section("CLASH", 376)
	selectRow("Select Clash Dial", 3, 396, idClashSel, idClashEdit)
	lblClash = slider(426, idLessClash, idMoreClash)
	startRow(2, 460, idStartClash, idHotClash)

	chkShow = check("Show boxes on screen", left, 500, full, idShow)
	muted[child("STATIC", "red = fishing   green = !   yellow = collecting   cyan = clash", 0, left+24, 522, full-12, 18, 0, tiny)] = true
	lblStatus = child("STATIC", "Idle", center, 0, 546, width, 20, 0, normal)
	lblDetail = child("STATIC", "", center, 0, 566, width, 20, 0, normal)
	muted[lblDetail] = true

	// The outline strips: owned by the main window, click-through, never focused.
	for i, class := range outlineClasses {
		for j := range outlines[i] {
			const exStyle = 0x00000008 | 0x00000080 | 0x00080000 | 0x00000020 | 0x08000000
			h, _, _ := pCreateWindowEx.Call(exStyle, str(class), str(""), 0x80000000,
				0, 0, 1, 1, mainWnd, 0, instance, 0)
			pSetLayeredAttrs.Call(h, 0, 255, 2)
			outlines[i][j] = h
		}
	}
	restore()
	filling = false
	showLookahead()
	showLead()
	showClashLead()
	showKey()
	for i := range btnHot {
		showHot(i)
	}

	registerHotkeys()
	pSetTimer.Call(mainWnd, 1, 100, 0)
	pShowWindow.Call(mainWnd, 5)

	var m message
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		// while a start key is being chosen, the next key press is the choice
		if capturing >= 0 && (m.Message == wmKeyDown || m.Message == wmSysKeyDown) {
			captureKey(int(m.WParam))
			continue
		}
		// lets Tab move between the number boxes
		if used, _, _ := pIsDialogMessage.Call(mainWnd, uintptr(unsafe.Pointer(&m))); used != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
