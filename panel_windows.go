package main

/*
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <wchar.h>

typedef void (*SubmitReport)(const char*, int, const char*, int, const char*, int);
static inline SubmitReport findPanel(void) {
    if (!GetModuleHandleW(L"BrowserAutomationStudio.exe") ||
        !GetModuleHandleW(L"Qt5Widgets.dll") || !GetModuleHandleW(L"Qt5Core.dll")) return NULL;
    HMODULE self;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
                            GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                            (LPCWSTR)&findPanel, &self)) return NULL;
    wchar_t path[32768];
    const wchar_t filename[] = L"curlpro_panel64.dll";
    DWORD length = GetModuleFileNameW(self, path, ARRAYSIZE(path));
    if (!length || length >= ARRAYSIZE(path)) return NULL;
    wchar_t *tail = wcsrchr(path, L'\\');
    if (!tail || (size_t)(tail + 1 - path) + ARRAYSIZE(filename) > ARRAYSIZE(path)) return NULL;
    memcpy(tail + 1, filename, sizeof(filename));
    // Keep this reference for the lifetime of the core. Queued Qt callbacks
    // can still be running when BAS releases a particular worker thread.
    HMODULE panel = LoadLibraryExW(path, NULL, LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR |
                                  LOAD_LIBRARY_SEARCH_SYSTEM32);
    return panel ? (SubmitReport)GetProcAddress(panel, "SubmitV2") : NULL;
}
static inline void deliverPanel(SubmitReport send, const char* data, int length,
                               const char* out, int outSize, const char* in, int inSize) {
    send(data, length, out, outSize, in, inSize);
}
*/
import "C"

import (
	"encoding/json"
	"sync"
	"unsafe"
)

var panelProc = sync.OnceValue(func() C.SubmitReport { return C.findPanel() })

func studioReport(row panelRow) {
	if send := panelProc(); send != nil {
		row.SentBinary = row.SentBinary || binaryBody(row.SentData)
		row.ReceivedBinary = row.ReceivedBinary || binaryBody(row.ReceivedData)
		// Pass the original bytes separately. A pair of 64 MiB buffers
		// encoded as Base64 would overflow Qt 5's JSON document format.
		if data, err := json.Marshal(row); err == nil {
			C.deliverPanel(send, panelPtr(data), C.int(len(data)),
				panelPtr(row.SentData), C.int(len(row.SentData)),
				panelPtr(row.ReceivedData), C.int(len(row.ReceivedData)))
		}
	}
}

func panelPtr(data []byte) *C.char {
	return (*C.char)(unsafe.Pointer(unsafe.SliceData(data)))
}
