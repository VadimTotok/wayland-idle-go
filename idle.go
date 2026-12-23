//go:build linux && cgo

package wlidle

/*
#cgo pkg-config: wayland-client
#cgo CFLAGS: -I${SRCDIR}
#cgo LDFLAGS: -lwayland-client

#include <stdlib.h>
#include <stdint.h>
#include <errno.h>
#include <poll.h>
#include <wayland-client.h>
#include "ext-idle-notify-v1-client-protocol.h"

extern void wlidleGoIdled(uintptr_t handle);
extern void wlidleGoResumed(uintptr_t handle);
extern void wlidleGoGlobal(uintptr_t handle, struct wl_registry *reg,
                           uint32_t name, char *iface, uint32_t version);

static void wlidleCbIdled(void *data, struct ext_idle_notification_v1 *obj) {
	wlidleGoIdled((uintptr_t)data);
}

static void wlidleCbResumed(void *data, struct ext_idle_notification_v1 *obj) {
	wlidleGoResumed((uintptr_t)data);
}

static const struct ext_idle_notification_v1_listener wlidleNotifListener = {
	.idled = wlidleCbIdled,
	.resumed = wlidleCbResumed,
};

static void wlidleCbGlobal(void *data, struct wl_registry *reg,
                           uint32_t name, const char *iface, uint32_t version) {
	wlidleGoGlobal((uintptr_t)data, reg, name, (char *)iface, version);
}

static void wlidleCbGlobalRemove(void *data, struct wl_registry *reg, uint32_t name) {}

static const struct wl_registry_listener wlidleRegListener = {
	.global = wlidleCbGlobal,
	.global_remove = wlidleCbGlobalRemove,
};

static void wlidleAddNotifListener(struct ext_idle_notification_v1 *notif, uintptr_t data) {
	ext_idle_notification_v1_add_listener(notif, &wlidleNotifListener, (void *)data);
}

static void wlidleAddRegListener(struct wl_registry *reg, uintptr_t data) {
	wl_registry_add_listener(reg, &wlidleRegListener, (void *)data);
}

static struct ext_idle_notification_v1 *
wlidleCreateIdleNotif(struct ext_idle_notifier_v1 *notifier, uint32_t timeout, struct wl_seat *seat) {
	return ext_idle_notifier_v1_get_idle_notification(notifier, timeout, seat);
}

static struct ext_idle_notification_v1 *
wlidleCreateInputIdleNotif(struct ext_idle_notifier_v1 *notifier, uint32_t timeout, struct wl_seat *seat) {
	return ext_idle_notifier_v1_get_input_idle_notification(notifier, timeout, seat);
}

static int wlidlePollRead(int fd, int timeout_ms) {
	struct pollfd pfd = { .fd = fd, .events = POLLIN };
	int ret = poll(&pfd, 1, timeout_ms);
	if (ret < 0) {
		if (errno == EINTR) return 0;
		return -1;
	}
	if (ret == 0) return 0;
	if (pfd.revents & POLLIN) return 1;
	return -2;
}
*/
import "C"

import (
	"context"
	"errors"
	"runtime"
	"runtime/cgo"
	"sync"
	"time"
	"unsafe"
)

// ErrNoDisplay is returned when the Wayland display cannot be reached.
var ErrNoDisplay = errors.New("wlidle: wayland display not available")

// ErrNoSeat is returned when the compositor does not advertise wl_seat.
var ErrNoSeat = errors.New("wlidle: wl_seat global not found")

// ErrNotSupported is returned when the compositor does not support ext-idle-notify-v1.
var ErrNotSupported = errors.New("wlidle: compositor does not support ext-idle-notify-v1")

// Watcher tracks user idle state via the ext-idle-notify-v1 Wayland protocol.
type Watcher struct {
	handle  cgo.Handle
	mu      sync.RWMutex
	isIdle  bool
	timeout time.Duration
	closed  bool

	display         *C.struct_wl_display
	registry        *C.struct_wl_registry
	seat            *C.struct_wl_seat
	notifier        *C.struct_ext_idle_notifier_v1
	notifierVersion uint32
	notif           *C.struct_ext_idle_notification_v1

	cancel   context.CancelFunc
	loopDone chan struct{}
}

// New connects to WAYLAND_DISPLAY and starts watching for user idle.
// Returns ErrNoDisplay, ErrNoSeat or ErrNotSupported if the compositor
// cannot support the protocol.
func New(timeout time.Duration) (*Watcher, error) {
	if timeout <= 0 {
		return nil, errors.New("wlidle: timeout must be positive")
	}

	w := &Watcher{
		timeout:  timeout,
		loopDone: make(chan struct{}),
	}
	w.handle = cgo.NewHandle(w)

	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel

	initErr := make(chan error, 1)
	go w.run(ctx, initErr)

	if err := <-initErr; err != nil {
		<-w.loopDone
		w.handle.Delete()
		return nil, err
	}

	return w, nil
}

func (w *Watcher) run(ctx context.Context, initErr chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(w.loopDone)
	defer w.cleanupC()

	if err := w.init(); err != nil {
		initErr <- err
		return
	}
	initErr <- nil

	fd := C.wl_display_get_fd(w.display)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		for C.wl_display_prepare_read(w.display) != 0 {
			if C.wl_display_dispatch_pending(w.display) < 0 {
				return
			}
		}

		if C.wl_display_flush(w.display) < 0 {
			C.wl_display_cancel_read(w.display)
			return
		}

		ret := C.wlidlePollRead(fd, 100)
		if ret > 0 {
			if C.wl_display_read_events(w.display) < 0 {
				return
			}
			if C.wl_display_dispatch_pending(w.display) < 0 {
				return
			}
		} else if ret == 0 {
			C.wl_display_cancel_read(w.display)
		} else {
			C.wl_display_cancel_read(w.display)
			return
		}
	}
}

func (w *Watcher) init() error {
	w.display = C.wl_display_connect(nil)
	if w.display == nil {
		return ErrNoDisplay
	}

	w.registry = C.wl_display_get_registry(w.display)
	if w.registry == nil {
		return errors.New("wlidle: wl_display_get_registry failed")
	}

	C.wlidleAddRegListener(w.registry, C.uintptr_t(w.handle))
	C.wl_display_roundtrip(w.display)

	if w.seat == nil {
		return ErrNoSeat
	}
	if w.notifier == nil {
		return ErrNotSupported
	}

	if err := w.armLocked(); err != nil {
		return err
	}
	C.wl_display_roundtrip(w.display)
	return nil
}

func (w *Watcher) armLocked() error {
	ms := C.uint32_t(w.timeout.Milliseconds())
	var notif *C.struct_ext_idle_notification_v1

	if w.notifierVersion >= 2 {
		notif = C.wlidleCreateInputIdleNotif(w.notifier, ms, w.seat)
	} else {
		notif = C.wlidleCreateIdleNotif(w.notifier, ms, w.seat)
	}

	if notif == nil {
		return errors.New("wlidle: get_idle_notification failed")
	}

	C.wlidleAddNotifListener(notif, C.uintptr_t(w.handle))
	w.notif = notif
	return nil
}

// Idle reports whether the user has been idle for at least the configured timeout.
// Safe to call from any goroutine.
func (w *Watcher) Idle() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.isIdle
}

// Close stops the event loop and releases all Wayland resources.
// Safe to call multiple times.
func (w *Watcher) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	w.mu.Unlock()

	if w.cancel != nil {
		w.cancel()
	}
	<-w.loopDone
	w.handle.Delete()
	return nil
}

func (w *Watcher) cleanupC() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.notif != nil {
		C.ext_idle_notification_v1_destroy(w.notif)
		w.notif = nil
	}
	if w.notifier != nil {
		C.ext_idle_notifier_v1_destroy(w.notifier)
		w.notifier = nil
	}
	if w.seat != nil {
		C.wl_seat_destroy(w.seat)
		w.seat = nil
	}
	if w.registry != nil {
		C.wl_registry_destroy(w.registry)
		w.registry = nil
	}
	if w.display != nil {
		C.wl_display_disconnect(w.display)
		w.display = nil
	}
}

//export wlidleGoIdled
func wlidleGoIdled(handle C.uintptr_t) {
	h := cgo.Handle(handle)
	w := h.Value().(*Watcher)
	w.mu.Lock()
	w.isIdle = true
	w.mu.Unlock()
}

//export wlidleGoResumed
func wlidleGoResumed(handle C.uintptr_t) {
	h := cgo.Handle(handle)
	w := h.Value().(*Watcher)
	w.mu.Lock()
	w.isIdle = false
	w.mu.Unlock()
}

//export wlidleGoGlobal
func wlidleGoGlobal(handle C.uintptr_t, reg *C.struct_wl_registry,
	name C.uint32_t, iface *C.char, version C.uint32_t) {

	h := cgo.Handle(handle)
	w := h.Value().(*Watcher)

	switch C.GoString(iface) {
	case "wl_seat":
		if w.seat == nil {
			seat := C.wl_registry_bind(reg, name, &C.wl_seat_interface, 1)
			if seat != nil {
				w.seat = (*C.struct_wl_seat)(unsafe.Pointer(seat))
			}
		}

	case "ext_idle_notifier_v1":
		if w.notifier == nil {
			ver := version
			if ver > 2 {
				ver = 2
			}
			w.notifierVersion = uint32(ver)

			notifier := C.wl_registry_bind(reg, name, &C.ext_idle_notifier_v1_interface, ver)
			if notifier != nil {
				w.notifier = (*C.struct_ext_idle_notifier_v1)(unsafe.Pointer(notifier))
			}
		}
	}
}
