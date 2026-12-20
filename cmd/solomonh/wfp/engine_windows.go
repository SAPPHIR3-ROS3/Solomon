//go:build windows

package wfp

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	fwpmSessionDynamic     = 0x00000001
	rpcCAuthnWinNT         = 10
	fwpActionBlock         = 0x00001001
	fwpActionPermit        = 0x00001002
	fwpMatchEqual          = 0
	fwpMatchFlagsNoneSet   = 8
	fwpDataTypeUint8       = 1
	fwpDataTypeUint32      = 3
	fwpDataTypeDescriptor  = 14
	fwpConditionIsLoopback = 0x00000001
	matchFilterAccess      = "0x1"
	permitWeight           = 15
	blockWeight            = 1
)

var (
	modFwpuclnt           = windows.NewLazySystemDLL("fwpuclnt.dll")
	procFwpmEngineOpen0   = modFwpuclnt.NewProc("FwpmEngineOpen0")
	procFwpmEngineClose0  = modFwpuclnt.NewProc("FwpmEngineClose0")
	procFwpmSubLayerAdd0  = modFwpuclnt.NewProc("FwpmSubLayerAdd0")
	procFwpmFilterAdd0    = modFwpuclnt.NewProc("FwpmFilterAdd0")
	procFwpmFilterDelete0 = modFwpuclnt.NewProc("FwpmFilterDeleteById0")

	guardedLayers = []windows.GUID{
		{Data1: 0xc38d57d1, Data2: 0x05a7, Data3: 0x4c33, Data4: [8]byte{0x90, 0x4f, 0x7f, 0xbc, 0xee, 0xe6, 0x0e, 0x82}},
		{Data1: 0x4a72393b, Data2: 0x319f, Data3: 0x44bc, Data4: [8]byte{0x84, 0xc3, 0xba, 0x54, 0xdc, 0xb3, 0xb6, 0xb4}},
		{Data1: 0xe1cd9fe7, Data2: 0xf4b5, Data3: 0x4273, Data4: [8]byte{0x96, 0xc0, 0x59, 0x2e, 0x48, 0x7b, 0x86, 0x50}},
		{Data1: 0xa3b42c97, Data2: 0x9f04, Data3: 0x4672, Data4: [8]byte{0xb8, 0x7e, 0xce, 0xe9, 0xc4, 0x83, 0x25, 0x7f}},
	}
	conditionUserID = windows.GUID{Data1: 0xaf043a0a, Data2: 0xb34d, Data3: 0x4f86, Data4: [8]byte{0x97, 0x9c, 0xc9, 0x03, 0x71, 0xaf, 0x6e, 0x66}}
	conditionFlags  = windows.GUID{Data1: 0x632ce23b, Data2: 0x5167, Data3: 0x435c, Data4: [8]byte{0x86, 0xd7, 0xe9, 0x03, 0x68, 0x4a, 0xa8, 0x0c}}
)

type fwpmDisplayData0 struct {
	name        *uint16
	description *uint16
}

type fwpmSession0 struct {
	sessionKey           windows.GUID
	displayData          fwpmDisplayData0
	flags                uint32
	txnWaitTimeoutInMSec uint32
	processID            uint32
	sid                  uintptr
	username             *uint16
	kernelMode           int32
}

type fwpByteBlob struct {
	size uint32
	data *byte
}

type fwpValue0 struct {
	dataType uint32
	value    uintptr
}

type fwpmFilterCondition0 struct {
	fieldKey       windows.GUID
	matchType      uint32
	conditionValue fwpValue0
}

type fwpmAction0 struct {
	actionType uint32
	filterType windows.GUID
}

type fwpmFilter0 struct {
	filterKey           windows.GUID
	displayData         fwpmDisplayData0
	flags               uint32
	providerKey         *windows.GUID
	providerData        fwpByteBlob
	layerKey            windows.GUID
	subLayerKey         windows.GUID
	weight              fwpValue0
	numFilterConditions uint32
	filterCondition     *fwpmFilterCondition0
	action              fwpmAction0
	_                   [4]byte
	providerContextKey  windows.GUID
	reserved            *windows.GUID
	filterID            uint64
	effectiveWeight     fwpValue0
}

type fwpmSubLayer0 struct {
	subLayerKey  windows.GUID
	displayData  fwpmDisplayData0
	flags        uint32
	providerKey  *windows.GUID
	providerData fwpByteBlob
	weight       uint16
}

type engine struct {
	handle   uintptr
	subLayer windows.GUID
}

func openEngine() (*engine, error) {
	name, _ := windows.UTF16PtrFromString("Solomon WFP Session")
	session := fwpmSession0{displayData: fwpmDisplayData0{name: name}, flags: fwpmSessionDynamic}
	var handle uintptr
	if r1, _, _ := procFwpmEngineOpen0.Call(0, rpcCAuthnWinNT, 0, uintptr(unsafe.Pointer(&session)), uintptr(unsafe.Pointer(&handle))); r1 != 0 {
		return nil, fmt.Errorf("FwpmEngineOpen0 failed: 0x%x", r1)
	}
	subLayer, err := windows.GenerateGUID()
	if err != nil {
		_, _, _ = procFwpmEngineClose0.Call(handle)
		return nil, err
	}
	current := &engine{handle: handle, subLayer: subLayer}
	layerName, _ := windows.UTF16PtrFromString("Solomon managed commands")
	layer := fwpmSubLayer0{subLayerKey: subLayer, displayData: fwpmDisplayData0{name: layerName}, weight: 0x8000}
	if r1, _, _ := procFwpmSubLayerAdd0.Call(handle, uintptr(unsafe.Pointer(&layer)), 0); r1 != 0 {
		current.close()
		return nil, fmt.Errorf("FwpmSubLayerAdd0 failed: 0x%x", r1)
	}
	return current, nil
}

func (e *engine) close() {
	if e.handle != 0 {
		_, _, _ = procFwpmEngineClose0.Call(e.handle)
		e.handle = 0
	}
}

func (e *engine) addPermits(sids []string) ([]uint64, error) {
	// Order matters: exempt groups and other restricted tokens are granted
	// before the managed users are denied, everyone else is granted after.
	sddl := "O:SYG:SYD:"
	for _, group := range append(append([]string{}, ExemptGroups...), "RC") {
		sddl += "(A;;" + matchFilterAccess + ";;;" + group + ")"
	}
	for _, sid := range sids {
		sddl += "(D;;" + matchFilterAccess + ";;;" + sid + ")"
	}
	for _, trustee := range []string{"WD", "AC", "S-1-15-2-2", "S-1-0-0"} {
		sddl += "(A;;" + matchFilterAccess + ";;;" + trustee + ")"
	}
	descriptor, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, fmt.Errorf("build WFP user condition: %w", err)
	}
	blob := fwpByteBlob{size: descriptor.Length(), data: (*byte)(unsafe.Pointer(descriptor))}
	condition := fwpmFilterCondition0{fieldKey: conditionUserID, matchType: fwpMatchEqual, conditionValue: fwpValue0{dataType: fwpDataTypeDescriptor, value: uintptr(unsafe.Pointer(&blob))}}
	ids, err := e.addEverywhere("Solomon unmanaged traffic", fwpActionPermit, permitWeight, &condition)
	runtime.KeepAlive(descriptor)
	runtime.KeepAlive(&blob)
	return ids, err
}

func (e *engine) addBlocks() ([]uint64, error) {
	condition := fwpmFilterCondition0{fieldKey: conditionFlags, matchType: fwpMatchFlagsNoneSet, conditionValue: fwpValue0{dataType: fwpDataTypeUint32, value: fwpConditionIsLoopback}}
	return e.addEverywhere("Solomon managed command direct traffic", fwpActionBlock, blockWeight, &condition)
}

func (e *engine) addEverywhere(label string, action uint32, weight uintptr, condition *fwpmFilterCondition0) ([]uint64, error) {
	name, _ := windows.UTF16PtrFromString(label)
	var ids []uint64
	for index, layer := range guardedLayers {
		filter := fwpmFilter0{
			displayData:         fwpmDisplayData0{name: name},
			layerKey:            layer,
			subLayerKey:         e.subLayer,
			weight:              fwpValue0{dataType: fwpDataTypeUint8, value: weight},
			numFilterConditions: 1,
			filterCondition:     condition,
			action:              fwpmAction0{actionType: action},
		}
		var id uint64
		r1, _, _ := procFwpmFilterAdd0.Call(e.handle, uintptr(unsafe.Pointer(&filter)), 0, uintptr(unsafe.Pointer(&id)))
		runtime.KeepAlive(condition)
		if r1 != 0 {
			e.remove(ids)
			return nil, fmt.Errorf("FwpmFilterAdd0 failed on layer %d: 0x%x", index, r1)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (e *engine) remove(ids []uint64) {
	for _, id := range ids {
		_, _, _ = procFwpmFilterDelete0.Call(e.handle, uintptr(id))
	}
}
