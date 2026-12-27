LSM source code

Rebuild the exe (needs Go 1.21 or newer, https://go.dev/dl), in this folder:

    go build -trimpath -ldflags "-H windowsgui -s -w" -o LSM.exe

detect.go            finds the fishing bar and fish line (colours are listed at the top)
control.go           decides when to hold the mouse while fishing
mark.go              finds the yellow "!"
fisher.go            cast / wait / click / reel cycle (timings are at the top)
tree.go              collecting (trees and plants): finds the gold zone and the marker, decides when to press
clash.go             clash dial: finds the ring, reads the needle and the arc, decides when to click
settings.go          typed areas, outlines, start keys, saving to %APPDATA%\AutoFisher\settings.json
main_windows.go      window (dark theme), screen capture, mouse and key input, the three start keys
*_test.go            tests; the ones that replay recordings skip themselves if the recordings are missing
make_resources.py    draws the sword icon and writes lsm.ico and lsm_windows_amd64.syso
lsm_windows_amd64.syso   the icon and version info that go build links into the exe
