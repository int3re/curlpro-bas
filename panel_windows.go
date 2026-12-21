package main

/*
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <wchar.h>

typedef void (*SubmitReport)(const char*, int);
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
    return panel ? (SubmitReport)GetProcAddress(panel, "Submit") : NULL;
}
static inline void deliverPanel(SubmitReport send, const char* data, int length) {
    send(data, length);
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
		if data, err := json.Marshal(row); err == nil {
			C.deliverPanel(send, (*C.char)(unsafe.Pointer(&data[0])), C.int(len(data)))
		}
	}
}
