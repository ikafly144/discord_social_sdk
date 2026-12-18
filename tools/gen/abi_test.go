//go:build linux && amd64

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

type abiString struct {
	ptr  *uint8
	size uintptr
}

type abiProperties struct {
	size   uintptr
	keys   *abiString
	values *abiString
}

type abiAudioDevice struct {
	opaque unsafe.Pointer
}

type abiAudioDeviceSpan struct {
	ptr  *abiAudioDevice
	size uintptr
}

func makeABIString(s string) abiString {
	return abiString{
		ptr:  (*uint8)(unsafe.Pointer(unsafe.StringData(s))),
		size: uintptr(len(s)),
	}
}

func readABIString(ds *abiString) string {
	if ds == nil || ds.ptr == nil || ds.size == 0 {
		return ""
	}
	return string(unsafe.Slice(ds.ptr, int(ds.size)))
}

func makeABIProperties(m map[string]string) (abiProperties, func()) {
	if len(m) == 0 {
		return abiProperties{}, func() {}
	}
	keys := make([]abiString, 0, len(m))
	values := make([]abiString, 0, len(m))
	pinned := make([][]byte, 0, len(m)*2)

	for k, v := range m {
		kBytes := []byte(k)
		vBytes := []byte(v)
		pinned = append(pinned, kBytes, vBytes)

		var kPtr, vPtr *uint8
		if len(kBytes) > 0 {
			kPtr = &kBytes[0]
		}
		if len(vBytes) > 0 {
			vPtr = &vBytes[0]
		}
		keys = append(keys, abiString{ptr: kPtr, size: uintptr(len(kBytes))})
		values = append(values, abiString{ptr: vPtr, size: uintptr(len(vBytes))})
	}
	props := abiProperties{
		size:   uintptr(len(m)),
		keys:   &keys[0],
		values: &values[0],
	}
	return props, func() {
		runtime.KeepAlive(keys)
		runtime.KeepAlive(values)
		runtime.KeepAlive(pinned)
	}
}

func readABIProperties(p abiProperties) map[string]string {
	if p.size == 0 || p.keys == nil || p.values == nil {
		return make(map[string]string)
	}
	n := int(p.size)
	keys := unsafe.Slice(p.keys, n)
	values := unsafe.Slice(p.values, n)
	result := make(map[string]string, n)
	for i := 0; i < n; i++ {
		k := readABIString(&keys[i])
		result[k] = readABIString(&values[i])
	}
	return result
}

const abiTestCSource = `
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

typedef struct {
    uint8_t* ptr;
    size_t size;
} DString;

typedef struct {
    size_t size;
    DString* keys;
    DString* values;
} DProps;

typedef struct {
    void* opaque;
} DAudioDevice;

typedef struct {
    DAudioDevice* ptr;
    size_t size;
} DAudioDeviceSpan;

static int str_eq(DString s, const char* expected) {
    size_t n = strlen(expected);
    if (s.size != n) return 0;
    if (n == 0) return 1;
    return memcmp(s.ptr, expected, n) == 0;
}

int test_string_by_value(uintptr_t self, DString value) {
    if (self != 0x1234) return -1;
    return str_eq(value, "party-42") ? 1 : 0;
}

int test_string_by_ptr(uintptr_t self, DString* value) {
    if (self != 0x1234 || value == NULL) return -1;
    return str_eq(*value, "large-img") ? 1 : 0;
}

int test_free_props(DProps props) {
    if (props.size != 2 || props.keys == NULL || props.values == NULL) return -1;
    int saw_empty = 0, saw_foo = 0;
    for (size_t i = 0; i < props.size; i++) {
        if (str_eq(props.keys[i], "") && str_eq(props.values[i], "empty-val")) saw_empty = 1;
        if (str_eq(props.keys[i], "foo") && str_eq(props.values[i], "bar")) saw_foo = 1;
    }
    return (saw_empty && saw_foo) ? 1 : 0;
}

typedef void (*InputDevicesCB)(DAudioDeviceSpan devices, void* userData);
typedef void (*TokenExchangeCB)(void* result, DString access, DString refresh, int32_t tokenType, int32_t expiresIn, DString scopes, void* userData);
typedef void (*LobbyCB)(void* userData);

int test_create_or_join(uintptr_t self, DString secret, DProps lobbyMeta, DProps memberMeta, LobbyCB cb, void* freeFn, void* userData) {
    if (self != 0x5678) return -1;
    if (!str_eq(secret, "sec-xyz")) return -2;
    if (lobbyMeta.size != 1 || !str_eq(lobbyMeta.keys[0], "lk") || !str_eq(lobbyMeta.values[0], "lv")) return -3;
    if (memberMeta.size != 1 || !str_eq(memberMeta.keys[0], "mk") || !str_eq(memberMeta.values[0], "mv")) return -4;
    if ((uintptr_t)freeFn != 0x99 || (uintptr_t)userData != 77) return -5;
    if (cb != NULL) cb(userData);
    return 1;
}

void trigger_input_devices(InputDevicesCB cb, void* userData) {
    DAudioDevice devs[2];
    devs[0].opaque = (void*)0xA1;
    devs[1].opaque = (void*)0xB2;
    DAudioDeviceSpan span;
    span.ptr = devs;
    span.size = 2;
    cb(span, userData);
}

void trigger_token_exchange(TokenExchangeCB cb, void* userData) {
    DString access = {(uint8_t*)"tok-access", 10};
    DString refresh = {(uint8_t*)"tok-refresh", 11};
    DString scopes = {(uint8_t*)"identify email", 14};
    cb((void*)0xCAFE, access, refresh, 3, 3600, scopes, userData);
}

typedef struct {
    uintptr_t opaque;
} DHandle;

bool fill_handle_out(void* self, DHandle* out) {
    if (self == NULL || out == NULL) return false;
    out->opaque = (uintptr_t)0xCAFEBABEULL;
    return true;
}

uint64_t return_false_with_dirty_upper_rax(void) {
    return 0x123456789ABCDE00ULL;
}
`

func TestLinuxAMD64ABIStructByValueAndCallbacks(t *testing.T) {
	dir := t.TempDir()
	cPath := filepath.Join(dir, "abiprobe.c")
	soPath := filepath.Join(dir, "libabiprobe.so")
	if err := os.WriteFile(cPath, []byte(abiTestCSource), 0644); err != nil {
		t.Fatalf("write C source: %v", err)
	}
	if out, err := exec.Command("gcc", "-shared", "-fPIC", "-o", soPath, cPath).CombinedOutput(); err != nil {
		t.Fatalf("compile shared lib: %v\n%s", err, string(out))
	}

	lib, err := purego.Dlopen(soPath, purego.RTLD_NOW)
	if err != nil {
		t.Fatalf("dlopen: %v", err)
	}
	defer func() { _ = purego.Dlclose(lib) }()

	var (
		fnStringVal func(uintptr, abiString) int32
		fnStringPtr func(uintptr, uintptr) int32
		fnFreeProps func(abiProperties) int32
		fnLobby     func(uintptr, abiString, abiProperties, abiProperties, uintptr, uintptr, uintptr) int32
		fnTrigDevs  func(uintptr, uintptr)
		fnTrigTok   func(uintptr, uintptr)
	)
	purego.RegisterLibFunc(&fnStringVal, lib, "test_string_by_value")
	purego.RegisterLibFunc(&fnStringPtr, lib, "test_string_by_ptr")
	purego.RegisterLibFunc(&fnFreeProps, lib, "test_free_props")
	purego.RegisterLibFunc(&fnLobby, lib, "test_create_or_join")
	purego.RegisterLibFunc(&fnTrigDevs, lib, "trigger_input_devices")
	purego.RegisterLibFunc(&fnTrigTok, lib, "trigger_token_exchange")

	party := "party-42"
	if got := fnStringVal(0x1234, makeABIString(party)); got != 1 {
		t.Fatalf("test_string_by_value returned %d, want 1", got)
	}
	runtime.KeepAlive(party)

	large := "large-img"
	largeDS := makeABIString(large)
	if got := fnStringPtr(0x1234, uintptr(unsafe.Pointer(&largeDS))); got != 1 {
		t.Fatalf("test_string_by_ptr returned %d, want 1", got)
	}
	runtime.KeepAlive(large)
	runtime.KeepAlive(&largeDS)

	propsMap := map[string]string{"": "empty-val", "foo": "bar"}
	props, cleanupProps := makeABIProperties(propsMap)
	defer cleanupProps()
	if got := fnFreeProps(props); got != 1 {
		t.Fatalf("test_free_props returned %d, want 1", got)
	}
	roundTrip := readABIProperties(props)
	if len(roundTrip) != 2 || roundTrip[""] != "empty-val" || roundTrip["foo"] != "bar" {
		t.Fatalf("round-trip properties mismatch: %#v", roundTrip)
	}

	lobbyMeta, cleanupLM := makeABIProperties(map[string]string{"lk": "lv"})
	defer cleanupLM()
	memberMeta, cleanupMM := makeABIProperties(map[string]string{"mk": "mv"})
	defer cleanupMM()

	var lobbyCbCalled bool
	var lobbyUserData uintptr
	lobbyCb := purego.NewCallback(func(ud uintptr) uintptr {
		lobbyCbCalled = true
		lobbyUserData = ud
		return 0
	})
	secret := "sec-xyz"
	if got := fnLobby(0x5678, makeABIString(secret), lobbyMeta, memberMeta, lobbyCb, 0x99, 77); got != 1 {
		t.Fatalf("test_create_or_join returned %d, want 1", got)
	}
	runtime.KeepAlive(secret)
	if !lobbyCbCalled || lobbyUserData != 77 {
		t.Fatalf("lobby callback got called=%v ud=%d, want true/77", lobbyCbCalled, lobbyUserData)
	}

	var (
		gotDevUD   uintptr
		gotDevSize uintptr
		gotDev0    uintptr
		gotDev1    uintptr
	)
	devCb := purego.NewCallback(func(span abiAudioDeviceSpan, ud uintptr) uintptr {
		gotDevUD = ud
		gotDevSize = span.size
		if span.ptr != nil && span.size == 2 {
			devs := unsafe.Slice(span.ptr, int(span.size))
			gotDev0 = uintptr(devs[0].opaque)
			gotDev1 = uintptr(devs[1].opaque)
		}
		return 0
	})
	fnTrigDevs(devCb, 37)
	if gotDevUD != 37 || gotDevSize != 2 || gotDev0 != 0xA1 || gotDev1 != 0xB2 {
		t.Fatalf("input devices callback mismatch: ud=%d size=%d dev0=%#x dev1=%#x", gotDevUD, gotDevSize, gotDev0, gotDev1)
	}

	var (
		gotRes, gotUD             uintptr
		gotType, gotExpires       int32
		gotAcc, gotRef, gotScopes string
	)
	tokCb := purego.NewCallback(func(res uintptr, access abiString, refresh abiString, tokenType uintptr, expiresIn uintptr, scopes abiString, ud uintptr) uintptr {
		gotRes = res
		gotAcc = readABIString(&access)
		gotRef = readABIString(&refresh)
		gotType = int32(tokenType)
		gotExpires = int32(expiresIn)
		gotScopes = readABIString(&scopes)
		gotUD = ud
		return 0
	})
	fnTrigTok(tokCb, 123)
	if gotRes != 0xCAFE || gotUD != 123 || gotType != 3 || gotExpires != 3600 ||
		gotAcc != "tok-access" || gotRef != "tok-refresh" || gotScopes != "identify email" {
		t.Fatalf("token exchange callback mismatch: res=%#x ud=%d type=%d exp=%d acc=%q ref=%q scopes=%q",
			gotRes, gotUD, gotType, gotExpires, gotAcc, gotRef, gotScopes)
	}
}

func growStackAndCallFill(depth int, fn func(unsafe.Pointer, unsafe.Pointer) bool) (uintptr, bool) {
	if depth > 0 {
		var pad [256]byte
		pad[0] = byte(depth)
		runtime.KeepAlive(pad)
		return growStackAndCallFill(depth-1, fn)
	}
	var self uintptr = 0x1234
	var out uintptr
	ok := fn(unsafe.Pointer(&self), unsafe.Pointer(&out))
	runtime.KeepAlive(self)
	return out, ok
}

func TestStackGrowthOutPointerAndBoolReturn(t *testing.T) {
	dir := t.TempDir()
	cPath := filepath.Join(dir, "stackprobe.c")
	soPath := filepath.Join(dir, "libstackprobe.so")
	if err := os.WriteFile(cPath, []byte(abiTestCSource), 0644); err != nil {
		t.Fatalf("write C source: %v", err)
	}
	if out, err := exec.Command("gcc", "-shared", "-fPIC", "-o", soPath, cPath).CombinedOutput(); err != nil {
		t.Fatalf("compile shared lib: %v\n%s", err, string(out))
	}

	lib, err := purego.Dlopen(soPath, purego.RTLD_NOW)
	if err != nil {
		t.Fatalf("dlopen: %v", err)
	}
	defer func() { _ = purego.Dlclose(lib) }()

	var (
		fnFillHandle func(unsafe.Pointer, unsafe.Pointer) bool
		fnDirtyFalse func() bool
	)
	purego.RegisterLibFunc(&fnFillHandle, lib, "fill_handle_out")
	purego.RegisterLibFunc(&fnDirtyFalse, lib, "return_false_with_dirty_upper_rax")

	if fnDirtyFalse() {
		t.Fatalf("return_false_with_dirty_upper_rax returned true, want false")
	}

	errCh := make(chan string, 200)
	doneCh := make(chan struct{}, 200)
	for i := 0; i < 200; i++ {
		depth := i % 16
		go func(d int) {
			defer func() { doneCh <- struct{}{} }()
			got, ok := growStackAndCallFill(d, fnFillHandle)
			if !ok || got != 0xCAFEBABE {
				errCh <- "fill_handle_out mismatch"
			}
		}(depth)
	}
	for i := 0; i < 200; i++ {
		<-doneCh
	}
	close(errCh)
	for msg := range errCh {
		t.Fatal(msg)
	}
}
