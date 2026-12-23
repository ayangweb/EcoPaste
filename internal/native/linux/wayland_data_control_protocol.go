//go:build linux

package linux

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// These mirror the public libwayland wire descriptors. libwayland has no
// dependency on generated C stubs for the data-control protocols, so the
// descriptors are built here for purego.
type wlInterface struct {
	name                 *byte
	version, methodCount int32
	methods              *wlMessage
	eventCount           int32
	events               *wlMessage
}

type wlMessage struct {
	name, signature *byte
	types           **wlInterface
}

type waylandDataControlProtocol struct {
	manager, device, source, offer *wlInterface
}

var (
	waylandDescriptorPinner runtime.Pinner
	waylandExtProtocol      *waylandDataControlProtocol
	waylandWLRProtocol      *waylandDataControlProtocol
)

func waylandCName(value string) *byte {
	bytes := append([]byte(value), 0)
	waylandDescriptorPinner.Pin(&bytes[0])
	return &bytes[0]
}

func waylandMessageDesc(name, signature string, types ...*wlInterface) wlMessage {
	message := wlMessage{name: waylandCName(name), signature: waylandCName(signature)}
	if len(types) > 0 {
		waylandDescriptorPinner.Pin(&types[0])
		message.types = unsafe.SliceData(types)
	}
	return message
}

func waylandInterfaceDesc(name string, version int32, methods, events []wlMessage) *wlInterface {
	iface := &wlInterface{
		name: waylandCName(name), version: version,
		methodCount: int32(len(methods)), eventCount: int32(len(events)),
	}
	if len(methods) > 0 {
		waylandDescriptorPinner.Pin(&methods[0])
		iface.methods = unsafe.SliceData(methods)
	}
	if len(events) > 0 {
		waylandDescriptorPinner.Pin(&events[0])
		iface.events = unsafe.SliceData(events)
	}
	waylandDescriptorPinner.Pin(iface)
	return iface
}

// buildWaylandDataControlProtocol defines the manager, device, source and offer
// interfaces shared by wlr-data-control-unstable-v1 and ext-data-control-v1.
func buildWaylandDataControlProtocol(prefix string, managerVersion, deviceVersion int32, seat *wlInterface) *waylandDataControlProtocol {
	offer := waylandInterfaceDesc(prefix+"_offer_v1", 1,
		[]wlMessage{
			waylandMessageDesc("receive", "sh", nil, nil),
			waylandMessageDesc("destroy", ""),
		},
		[]wlMessage{
			waylandMessageDesc("offer", "s", nil),
		},
	)
	source := waylandInterfaceDesc(prefix+"_source_v1", 1,
		[]wlMessage{
			waylandMessageDesc("offer", "s", nil),
			waylandMessageDesc("destroy", ""),
		},
		[]wlMessage{
			waylandMessageDesc("send", "sh", nil, nil),
			waylandMessageDesc("cancelled", ""),
		},
	)
	device := waylandInterfaceDesc(prefix+"_device_v1", deviceVersion,
		[]wlMessage{
			waylandMessageDesc("set_selection", "?o", source),
			waylandMessageDesc("destroy", ""),
			waylandMessageDesc("set_primary_selection", "?o", source),
		},
		[]wlMessage{
			waylandMessageDesc("data_offer", "n", offer),
			waylandMessageDesc("selection", "?o", offer),
			waylandMessageDesc("finished", ""),
			waylandMessageDesc("primary_selection", "?o", offer),
		},
	)
	manager := waylandInterfaceDesc(prefix+"_manager_v1", managerVersion,
		[]wlMessage{
			waylandMessageDesc("create_data_source", "n", source),
			waylandMessageDesc("get_data_device", "no", device, seat),
			waylandMessageDesc("destroy", ""),
		},
		nil,
	)
	return &waylandDataControlProtocol{manager: manager, device: device, source: source, offer: offer}
}

type waylandClientAPI struct {
	lib             uintptr
	connect         func(uintptr) uintptr
	disconnect      func(uintptr)
	getFD           func(uintptr) int32
	getError        func(uintptr) int32
	prepareRead     func(uintptr) int32
	cancelRead      func(uintptr)
	readEvents      func(uintptr) int32
	dispatchPending func(uintptr) int32
	flush           func(uintptr) int32
	roundtrip       func(uintptr) int32
	addListener     func(uintptr, uintptr, uintptr) int32
	marshal         func(uintptr, uint32, uintptr, uint32, uint32, uintptr) uintptr
	registryIface   *wlInterface
	seatIface       *wlInterface
}

var (
	waylandClientOnce sync.Once
	waylandClient     *waylandClientAPI
	waylandClientErr  error
	waylandHandleSeq  atomic.Uint64
	waylandWatchers   sync.Map
)

func waylandPointer(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

func loadWaylandClientAPI() (*waylandClientAPI, error) {
	waylandClientOnce.Do(func() {
		api := &waylandClientAPI{}
		lib, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			waylandClientErr = fmt.Errorf("load libwayland-client: %w", err)
			return
		}
		api.lib = lib
		symbols := []struct {
			name string
			dst  any
		}{
			{"wl_display_connect", &api.connect},
			{"wl_display_disconnect", &api.disconnect},
			{"wl_display_get_fd", &api.getFD},
			{"wl_display_get_error", &api.getError},
			{"wl_display_prepare_read", &api.prepareRead},
			{"wl_display_cancel_read", &api.cancelRead},
			{"wl_display_read_events", &api.readEvents},
			{"wl_display_dispatch_pending", &api.dispatchPending},
			{"wl_display_flush", &api.flush},
			{"wl_display_roundtrip", &api.roundtrip},
			{"wl_proxy_add_listener", &api.addListener},
			{"wl_proxy_marshal_array_flags", &api.marshal},
		}
		for _, symbol := range symbols {
			address, err := purego.Dlsym(lib, symbol.name)
			if err != nil {
				waylandClientErr = fmt.Errorf("resolve %s: %w", symbol.name, err)
				return
			}
			purego.RegisterFunc(symbol.dst, address)
		}
		registryAddress, err := purego.Dlsym(lib, "wl_registry_interface")
		if err != nil {
			waylandClientErr = fmt.Errorf("resolve wl_registry_interface: %w", err)
			return
		}
		seatAddress, err := purego.Dlsym(lib, "wl_seat_interface")
		if err != nil {
			waylandClientErr = fmt.Errorf("resolve wl_seat_interface: %w", err)
			return
		}
		api.registryIface = (*wlInterface)(waylandPointer(registryAddress))
		api.seatIface = (*wlInterface)(waylandPointer(seatAddress))
		waylandExtProtocol = buildWaylandDataControlProtocol("ext_data_control", 1, 1, api.seatIface)
		waylandWLRProtocol = buildWaylandDataControlProtocol("zwlr_data_control", 2, 2, api.seatIface)
		ensureWaylandCallbacks()
		waylandClient = api
	})
	return waylandClient, waylandClientErr
}

func (a *waylandClientAPI) bind(registry uintptr, global uint32, iface *wlInterface, version uint32) uintptr {
	var args [4]uintptr
	args[0] = uintptr(global)
	args[1] = uintptr(unsafe.Pointer(iface.name))
	args[2] = uintptr(version)
	args[3] = 0
	proxy := a.marshal(registry, 0, uintptr(unsafe.Pointer(iface)), version, 0, uintptr(unsafe.Pointer(&args[0])))
	runtime.KeepAlive(args)
	return proxy
}
