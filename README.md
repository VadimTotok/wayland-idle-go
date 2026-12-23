# wayland-idle-go

Go bindings for the [`ext-idle-notify-v1`](https://wayland.app/protocols/ext-idle-notify-v1) Wayland protocol. Reports when the user has been idle for a given duration directly from the compositor.

Works on any Wayland compositor supporting `ext-idle-notify-v1`, including **KWin (KDE Plasma)**, **Sway**, **Hyprland**, **Niri**, **River**, **COSMIC**, **Labwc**, **Wayfire**, and others. *(Note: GNOME/Mutter currently does not support this protocol).*

## Requirements

- **OS:** Linux with `CGO_ENABLED=1`
- **System libraries:** `libwayland-client`
  - Fedora / RHEL: `sudo dnf install wayland-devel`
  - Debian / Ubuntu: `sudo apt install libwayland-dev`
  - Arch Linux: `sudo pacman -S wayland`
- **Environment:** `WAYLAND_DISPLAY` must be set

## Installation

```bash
go get github.com/VadimTotok/wayland-idle-go
```

## Usage

```go
package main

import (
	"fmt"
	"log"
	"time"

	wlidle "github.com/VadimTotok/wayland-idle-go"
)

func main() {
	w, err := wlidle.New(3 * time.Minute)
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()

	for {
		if w.Idle() {
			fmt.Println("User is idle")
		}
		time.Sleep(time.Second)
	}
}
```

## API Reference

### `New`

```go
func New(timeout time.Duration) (*Watcher, error)
```

Connects to `WAYLAND_DISPLAY`, binds `wl_seat` and `ext_idle_notifier_v1`, and starts the Wayland event loop in a background goroutine.

**Possible errors:**
- `ErrNoDisplay` — `WAYLAND_DISPLAY` is not set or the display socket cannot be reached.
- `ErrNoSeat` — compositor did not advertise `wl_seat`.
- `ErrNotSupported` — compositor does not advertise `ext_idle_notifier_v1`.

### `Watcher.Idle`

```go
func (w *Watcher) Idle() bool
```

Reports whether the user has been idle for at least `timeout`. Safe for concurrent use across multiple goroutines.

### `Watcher.Close`

```go
func (w *Watcher) Close() error
```

Stops the background event loop and releases all allocated Wayland resources. Safe to call multiple times.

## How It Works

1. Connects to the Wayland display via `wl_display_connect`.
2. Reads globals through `wl_registry` to bind `wl_seat` and `ext_idle_notifier_v1`.
3. Creates an `ext_idle_notification_v1` object configured with the requested `timeout`:
   - **Protocol v2:** Uses `get_input_idle_notification`, which tracks raw user input (keyboard/mouse) and **ignores idle inhibitors** (such as full-screen video players).
   - **Protocol v1:** Falls back to `get_idle_notification`, which respects active idle inhibitors (`zwp_idle_inhibitor_v1`).
4. Polls the Wayland display socket in a background goroutine, updating internal state upon receiving `idled` and `resumed` events from the compositor.

## Protocol & Code Generation

`ext-idle-notify-v1` is a staging protocol from `wayland-protocols`. Pre-generated C bindings (`.h` and `.c` files via `wayland-scanner`) are committed to this repository so you don't need `wayland-protocols` installed to build your Go app.

To regenerate the C files after a protocol update:

```bash
make generate
```

## License

MIT
