// BAS can immediately unload a probed QLibrary without calling StartDll.
// Loading a c-shared Go runtime in that probe races its startup thread.
// Keep this library plain C. Only a real Call may start the companion DLL.
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <stdlib.h>
#include <wchar.h>

#define EXPORT __declspec(dllexport)
typedef char *(*Resize)(int, void *);
typedef void *(*Start)(void);
typedef void (*End)(void *);
typedef void (*Run)(char *, Resize, void *, void *, void *, unsigned int,
                    unsigned char *, unsigned char *);

typedef struct {
    SRWLOCK lock;
    void *client;
} Thread;

static INIT_ONCE once = INIT_ONCE_STATIC_INIT;
static Start start;
static End end;
static Run run;

static BOOL CALLBACK initialize(PINIT_ONCE ignored, PVOID parameter, PVOID *context) {
    (void)ignored;
    (void)parameter;
    (void)context;
    HMODULE self;
    wchar_t path[32768];
    const wchar_t filename[] = L"curlpro_core64.dll";
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
                            GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                            (LPCWSTR)&once, &self)) return FALSE;
    DWORD length = GetModuleFileNameW(self, path, ARRAYSIZE(path));
    if (!length || length >= ARRAYSIZE(path)) return FALSE;
    wchar_t *tail = wcsrchr(path, L'\\');
    if (!tail || (size_t)(tail + 1 - path) + ARRAYSIZE(filename) > ARRAYSIZE(path))
        return FALSE;
    memcpy(tail + 1, filename, sizeof(filename));
    // The acquired reference must outlive the BAS module and all Go workers.
    // FreeLibrary on a live Go runtime is unsafe even after EndThread.
    HMODULE core = LoadLibraryExW(path, NULL, LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR |
                                             LOAD_LIBRARY_SEARCH_SYSTEM32);
    if (!core) return FALSE;
    start = (Start)(void *)GetProcAddress(core, "StartThread");
    end = (End)(void *)GetProcAddress(core, "EndThread");
    run = (Run)(void *)GetProcAddress(core, "Call");
    return TRUE;
}

EXPORT void *StartDll(void) { return malloc(1); }
EXPORT void EndDll(void *dll) { free(dll); }
EXPORT void *StartThread(void) {
    Thread *t = calloc(1, sizeof(Thread));
    if (t) InitializeSRWLock(&t->lock);
    return t;
}
EXPORT void IddleThread(void *thread) { (void)thread; }
EXPORT void EndThread(void *thread) {
    Thread *t = thread;
    if (!t) return;
    AcquireSRWLockExclusive(&t->lock);
    if (t->client) end(t->client);
    ReleaseSRWLockExclusive(&t->lock);
    free(t);
}

EXPORT void Call(char *input, Resize resize, void *target, void *dll, void *thread,
                 unsigned int id, unsigned char *stop, unsigned char *failed) {
    Thread *t = thread;
    if (failed) *failed = 1;
    if (!t || !resize || !InitOnceExecuteOnce(&once, initialize, NULL, NULL) ||
        !start || !end || !run) return;
    AcquireSRWLockExclusive(&t->lock);
    if (!t->client) t->client = start();
    if (t->client) run(input, resize, target, dll, t->client, id, stop, failed);
    ReleaseSRWLockExclusive(&t->lock);
}
