package discord

import (
	"runtime"
	"unsafe"
)

// PropertiesFromMap constructs a Discord Properties struct backed by Go byte slices.
// The returned cleanup function must be called (e.g. via defer) after the SDK call finishes.
func PropertiesFromMap(m map[string]string) (Properties, func()) {
	if len(m) == 0 {
		return Properties{}, func() {}
	}
	keys := make([]String, 0, len(m))
	values := make([]String, 0, len(m))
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
		keys = append(keys, String{ptr: kPtr, size: uintptr(len(kBytes))})
		values = append(values, String{ptr: vPtr, size: uintptr(len(vBytes))})
	}

	props := Properties{
		size:   uintptr(len(m)),
		keys:   &keys[0],
		values: &values[0],
	}
	cleanup := func() {
		runtime.KeepAlive(keys)
		runtime.KeepAlive(values)
		runtime.KeepAlive(pinned)
	}
	return props, cleanup
}

// ToMap converts Properties into a Go map without freeing native memory.
func (p Properties) ToMap() map[string]string {
	if p.size == 0 || p.keys == nil || p.values == nil {
		return make(map[string]string)
	}
	n := int(p.size)
	keys := unsafe.Slice(p.keys, n)
	values := unsafe.Slice(p.values, n)
	result := make(map[string]string, n)
	for i := 0; i < n; i++ {
		k := discordStringToString(&keys[i])
		if k == "" {
			continue
		}
		result[k] = discordStringToString(&values[i])
	}
	return result
}

// ToMapAndFree converts Properties into a Go map and frees the C-allocated Properties buffers.
func (p Properties) ToMapAndFree() map[string]string {
	result := p.ToMap()
	if p.keys != nil || p.values != nil {
		FreeProperties(p)
	}
	return result
}
