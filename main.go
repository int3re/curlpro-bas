package main

/*
#include <stdlib.h>
#include <string.h>
#ifdef _WIN32
#include <windows.h>
#endif

typedef char* (*ResizeFunction)(int,void*);
static inline void pin_module(void) {
#ifdef _WIN32
    // A Go runtime cannot be unloaded safely while the host is running.
    HMODULE h;
    GetModuleHandleExA(GET_MODULE_HANDLE_EX_FLAG_PIN | GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS,
                       (LPCSTR)&pin_module, &h);
#endif
}
static inline int stopping(volatile unsigned char *p) { return p && *p; }
static inline int reply(ResizeFunction resize, void *target, void *bytes, int len) {
    char *buf = resize(len, target);
    if (!buf) return 0;
    memcpy(buf, bytes, len);
    return 1;
}
*/
import "C"

import (
	"context"
	"encoding/json"
	"sync"
	"time"
	"unsafe"

	cp "github.com/curlpro/curlpro"
)

// BAS owns the handles. No Go pointer crosses the ABI between invocations.
var threads sync.Map

//export StartDll
func StartDll() unsafe.Pointer {
	C.pin_module()
	return C.malloc(1)
}

//export EndDll
func EndDll(p unsafe.Pointer) { C.free(p) }

//export StartThread
func StartThread() unsafe.Pointer {
	p := C.malloc(1)
	threads.Store(p, &thread{})
	return p
}

//export EndThread
func EndThread(p unsafe.Pointer) {
	if v, ok := threads.LoadAndDelete(p); ok {
		t := v.(*thread)
		t.mu.Lock()
		t.closed = true
		t.close()
		t.mu.Unlock()
		C.free(p)
	}
}

//export IddleThread
func IddleThread(p unsafe.Pointer) {}

func dispatch(p unsafe.Pointer, input string, stop *C.uchar) (out result) {
	defer func() {
		if recover() != nil {
			out = result{"ok": false, "error": "internal CurlPro error"}
		}
	}()
	v, ok := threads.Load(p)
	if !ok {
		return result{"ok": false, "error": "missing BAS thread"}
	}
	t := v.(*thread)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return result{"ok": false, "error": "closed BAS thread"}
	}
	var c command
	if err := json.Unmarshal([]byte(input), &c); err != nil {
		return result{"ok": false, "error": err.Error()}
	}
	ctx := context.Background()
	if stop != nil && (c.Op == "request" || c.Op == "updates") {
		if C.stopping(stop) != 0 {
			return result{"ok": false, "error": "cancelled"}
		}
		cancellable, cancel := context.WithCancel(ctx)
		ctx = cancellable
		done := make(chan struct{})
		go func() {
			defer close(done)
			timer := time.NewTicker(40 * time.Millisecond)
			defer timer.Stop()
			for {
				select {
				case <-cancellable.Done():
					return
				case <-timer.C:
					if C.stopping(stop) != 0 {
						cancel()
						return
					}
				}
			}
		}()
		// BAS frees the stop flag on return, so join the watcher first.
		defer func() { cancel(); <-done }()
	}
	out, err := t.run(ctx, c)
	if err != nil {
		return result{"ok": false, "error": err.Error(), "code": cp.Code(err)}
	}
	out["ok"] = true
	return out
}

//export Call
func Call(input *C.char, resize C.ResizeFunction, target, dll, p unsafe.Pointer, id C.uint, stop, failed *C.uchar) {
	if failed != nil {
		*failed = 1
	}
	if resize == nil || input == nil {
		return
	}
	out := dispatch(p, C.GoString(input), stop)
	buf, err := json.Marshal(out)
	if err != nil || len(buf) > 1<<31-1 {
		return
	}
	if C.reply(resize, target, unsafe.Pointer(&buf[0]), C.int(len(buf))) != 0 && failed != nil {
		*failed = 0
	}
}

func main() {}
