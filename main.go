// cpu-throttle-indicator is a tiny tray applet that shows the CPU package
// temperature and flags when the CPU is *actively* being thermally throttled
// by the hardware.
//
// "Throttling now" is detected by watching the kernel's hardware throttle
// counters and reporting a positive delta between polls. A high absolute
// count only means throttling happened sometime since boot; an increasing
// count means it is happening right now.
//
// Display note: fyne/systray's SetTitle sets the StatusNotifierItem "Title"
// property, which GNOME's AppIndicator extension does NOT render as always-on
// panel text (only the Ayatana XAyatanaLabel property is rendered, and systray
// does not set it). To keep the temperature always visible we therefore render
// the number directly into the tray icon, color-coded for throttle state, and
// use the tooltip for detail on hover.
//
// Data sources (no root, no lm-sensors, no MSR access required):
//   - /sys/devices/system/cpu/cpu0/thermal_throttle/package_throttle_count
//   - /sys/devices/system/cpu/cpu*/thermal_throttle/core_throttle_count
//   - /sys/class/thermal/thermal_zoneN/temp  (the zone whose type is x86_pkg_temp)
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/systray"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	pollInterval = 2 * time.Second

	pkgCountPath = "/sys/devices/system/cpu/cpu0/thermal_throttle/package_throttle_count"
	pkgTimePath  = "/sys/devices/system/cpu/cpu0/thermal_throttle/package_throttle_total_time_ms"
	coreGlob     = "/sys/devices/system/cpu/cpu*/thermal_throttle/core_throttle_count"
)

// tempPath is resolved once at startup to the x86_pkg_temp thermal zone. Zone
// numbering is not stable across boots, so we discover it by type rather than
// hardcoding an index.
var tempPath string

func main() {
	tempPath = findPackageTempPath()
	systray.Run(onReady, func() {})
}

func onReady() {
	systray.SetTitle("--")
	systray.SetTooltip("CPU throttle indicator starting...")
	systray.SetIcon(renderIcon("--", colorOK))

	mCount := systray.AddMenuItem("Throttle events: --", "Lifetime hardware throttle events since boot")
	mCount.Disable()
	mTime := systray.AddMenuItem("Total throttled: --", "Lifetime time spent throttled since boot")
	mTime.Disable()
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit", "Exit the indicator")

	go func() {
		<-mQuit.ClickedCh
		systray.Quit()
	}()

	go poll(mCount, mTime)
}

func poll(mCount, mTime *systray.MenuItem) {
	// Baseline so we only flag throttling that starts after launch.
	lastPkg, lastCore := readCounts()
	var lastIconText string
	var lastIconThrottling bool
	first := true

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		temp, tempOK := readTemp()
		pkg, core := readCounts()
		throttling := pkg > lastPkg || core > lastCore
		lastPkg, lastCore = pkg, core

		iconText := "--"
		if tempOK {
			iconText = strconv.Itoa(temp)
		}

		// Re-render the icon only when the number or throttle state changes.
		if first || iconText != lastIconText || throttling != lastIconThrottling {
			c := colorOK
			if throttling {
				c = colorAlert
			}
			systray.SetIcon(renderIcon(iconText, c))
			lastIconText, lastIconThrottling, first = iconText, throttling, false
		}

		// Title is harmless here and shows up on desktops that render it.
		if throttling {
			systray.SetTitle(iconText + "C THROTTLE")
		} else {
			systray.SetTitle(iconText + "C")
		}

		tip := "CPU not throttling"
		if throttling {
			tip = "CPU is thermally THROTTLING right now"
		}
		if tempOK {
			tip = fmt.Sprintf("%s (package %dC)", tip, temp)
		}
		systray.SetTooltip(tip)

		mCount.SetTitle(fmt.Sprintf("Throttle events: %d", pkg))
		if ms, ok := readInt(pkgTimePath); ok {
			mTime.SetTitle(fmt.Sprintf("Total throttled: %d ms", ms))
		}

		<-ticker.C
	}
}

// readCounts returns the package throttle count (cpu0) and the sum of per-core
// throttle counts across all CPUs. Either rising indicates throttling.
func readCounts() (pkg, core int64) {
	pkg, _ = readInt(pkgCountPath)
	matches, _ := filepath.Glob(coreGlob)
	for _, m := range matches {
		if v, ok := readInt(m); ok {
			core += v
		}
	}
	return pkg, core
}

func readTemp() (int, bool) {
	if tempPath == "" {
		return 0, false
	}
	v, ok := readInt(tempPath)
	if !ok {
		return 0, false
	}
	return int(v / 1000), true // sysfs reports millidegrees C
}

func readInt(path string) (int64, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// findPackageTempPath locates the thermal zone whose type is x86_pkg_temp and
// returns its temp file, falling back to empty string if none is found.
func findPackageTempPath() string {
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, z := range zones {
		b, err := os.ReadFile(filepath.Join(z, "type"))
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(b)) == "x86_pkg_temp" {
			return filepath.Join(z, "temp")
		}
	}
	return ""
}

var (
	colorOK    = color.RGBA{R: 0x3a, G: 0x8f, B: 0x5a, A: 0xff} // muted green
	colorAlert = color.RGBA{R: 0xd6, G: 0x33, B: 0x2e, A: 0xff} // red
	colorText  = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff} // white
)

// goFace is the parsed font, loaded lazily and reused across renders.
var goFont = mustParseFont()

func mustParseFont() *opentype.Font {
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil
	}
	return f
}

// renderIcon draws the given short text (a temperature, or "--") centered on a
// solid rounded background of color bg, returning PNG bytes for the tray.
func renderIcon(text string, bg color.RGBA) []byte {
	const size = 48
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	// Rounded-ish filled background with a small transparent margin.
	const margin, radius = 3, 10
	fillRounded(img, image.Rect(margin, margin, size-margin, size-margin), radius, bg)

	if goFont != nil {
		// Pick a point size that keeps the text within the icon width.
		ptSize := 30.0
		if len(text) >= 3 {
			ptSize = 22.0
		}
		face, err := opentype.NewFace(goFont, &opentype.FaceOptions{
			Size: ptSize, DPI: 72, Hinting: font.HintingFull,
		})
		if err == nil {
			defer face.Close()
			d := &font.Drawer{Dst: img, Src: image.NewUniform(colorText), Face: face}
			adv := d.MeasureString(text)
			m := face.Metrics()
			x := (fixed.I(size) - adv) / 2
			y := (fixed.I(size)+m.Ascent-m.Descent)/2 - fixed.I(1)
			d.Dot = fixed.Point26_6{X: x, Y: y}
			d.DrawString(text)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

// fillRounded fills r with color c, skipping the four corners to approximate
// rounded corners of the given radius.
func fillRounded(img *image.RGBA, r image.Rectangle, radius int, c color.RGBA) {
	uni := image.NewUniform(c)
	draw.Draw(img, r, uni, image.Point{}, draw.Src)
	// Clear corner pixels outside the rounded region.
	for _, corner := range []image.Point{
		{X: r.Min.X, Y: r.Min.Y},
		{X: r.Max.X, Y: r.Min.Y},
		{X: r.Min.X, Y: r.Max.Y},
		{X: r.Max.X, Y: r.Max.Y},
	} {
		cx, cy := corner.X, corner.Y
		sx, sy := 1, 1
		if cx == r.Max.X {
			cx, sx = r.Max.X-radius, -1
		} else {
			cx = r.Min.X + radius
		}
		if cy == r.Max.Y {
			cy, sy = r.Max.Y-radius, -1
		} else {
			cy = r.Min.Y + radius
		}
		for dy := 0; dy < radius; dy++ {
			for dx := 0; dx < radius; dx++ {
				if dx*dx+dy*dy > radius*radius {
					img.Set(cx+sx*dx, cy+sy*dy, color.RGBA{})
				}
			}
		}
	}
}
