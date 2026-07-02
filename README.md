# cpu-throttle-indicator

A tiny system-tray applet that shows your CPU package temperature and
flags when the CPU is **actively being thermally throttled** by the
hardware. Built for GNOME (Ubuntu) with AppIndicator support.

## How throttle detection works

Showing temp is useful, but the more reliable throttling indicator is the kernel's
hardware throttle counters, which the CPU increments every time it clock-throttles
due to heat:

```
/sys/devices/system/cpu/cpu0/thermal_throttle/package_throttle_count
/sys/devices/system/cpu/cpu*/thermal_throttle/core_throttle_count
```

A high absolute count only means throttling happened sometime since boot. This
polls the counters every 2 seconds and reports **throttling now** when the
count rises between polls. No root, no lm-sensors, no MSR access required.

Temperature is read from the thermal zone whose type is `x86_pkg_temp` (resolved
at startup by type, since zone numbering is not stable across boots).

## What you see

- The tray icon shows the current package temperature as a number.
- The icon background is **green** normally and turns **red** while throttling.
- Hover for a tooltip with the current state and temperature.
- The menu shows lifetime throttle events and total time throttled since boot.

Note: the number is rendered *into the icon* rather than shown as panel text.
GNOME's AppIndicator extension only renders the Ayatana `XAyatanaLabel` property
as always-on text, and fyne/systray does not set it (its `SetTitle` sets the SNI
`Title` property instead). Drawing the number into the icon keeps the temperature
always visible without that dependency.

## Build

```
make build      # produces ./cpu-throttle-indicator (pure-Go, no cgo/GTK needed)
```

## Run

```
make run        # or ./cpu-throttle-indicator
```

## Install as a user service (starts on login)

The systemd unit's `ExecStart` points at the binary in this directory, so keep
the repo where it is (or edit `throttle-indicator.service` first).

```
make install    # copies the unit, enables + starts it
```

Check it / stop it:

```
systemctl --user status throttle-indicator.service
make uninstall
```
