//go:build linux

package linux

import (
	"testing"
	"unsafe"
)

func TestWaylandDataControlProtocolDefinitions(t *testing.T) {
	proto := buildWaylandDataControlProtocol("ext_data_control", 1, 1, nil)
	if got := waylandString(proto.manager.name); got != "ext_data_control_manager_v1" {
		t.Fatalf("manager name = %q", got)
	}
	if got := waylandString(proto.device.name); got != "ext_data_control_device_v1" {
		t.Fatalf("device name = %q", got)
	}
	if got := waylandString(proto.source.name); got != "ext_data_control_source_v1" {
		t.Fatalf("source name = %q", got)
	}
	if got := waylandString(proto.offer.name); got != "ext_data_control_offer_v1" {
		t.Fatalf("offer name = %q", got)
	}
	methods := unsafe.Slice(proto.manager.methods, proto.manager.methodCount)
	if len(methods) != 3 || waylandString(methods[1].name) != "get_data_device" || waylandString(methods[1].signature) != "no" {
		t.Fatalf("manager methods = %+v", methods)
	}
	types := unsafe.Slice(methods[1].types, 2)
	if types[0] != proto.device || types[1] != nil {
		t.Fatalf("get_data_device types = %v %v", types[0], types[1])
	}
	events := unsafe.Slice(proto.device.events, proto.device.eventCount)
	if len(events) != 4 || waylandString(events[1].name) != "selection" || waylandString(events[1].signature) != "?o" {
		t.Fatalf("device events = %+v", events)
	}
	if got := unsafe.Slice(events[1].types, 1)[0]; got != proto.offer {
		t.Fatalf("selection offer type = %v, want %v", got, proto.offer)
	}
	offerMethods := unsafe.Slice(proto.offer.methods, proto.offer.methodCount)
	if len(offerMethods) != 2 || waylandString(offerMethods[0].signature) != "sh" {
		t.Fatalf("offer methods = %+v", offerMethods)
	}
	offerEvents := unsafe.Slice(proto.offer.events, proto.offer.eventCount)
	if len(offerEvents) != 1 || waylandString(offerEvents[0].signature) != "s" {
		t.Fatalf("offer events = %+v", offerEvents)
	}
	if waylandString(methods[0].name) != "create_data_source" || waylandString(methods[0].signature) != "n" {
		t.Fatalf("manager create_data_source = %+v", methods[0])
	}
	deviceMethods := unsafe.Slice(proto.device.methods, proto.device.methodCount)
	if waylandString(deviceMethods[0].name) != "set_selection" || waylandString(deviceMethods[0].signature) != "?o" {
		t.Fatalf("device set_selection = %+v", deviceMethods[0])
	}
	if got := unsafe.Slice(deviceMethods[0].types, 1)[0]; got != proto.source {
		t.Fatalf("set_selection source type = %v, want %v", got, proto.source)
	}
	sourceMethods := unsafe.Slice(proto.source.methods, proto.source.methodCount)
	if len(sourceMethods) != 2 || waylandString(sourceMethods[0].name) != "offer" || waylandString(sourceMethods[0].signature) != "s" || waylandString(sourceMethods[1].name) != "destroy" {
		t.Fatalf("source methods = %+v", sourceMethods)
	}
	sourceEvents := unsafe.Slice(proto.source.events, proto.source.eventCount)
	if len(sourceEvents) != 2 || waylandString(sourceEvents[0].name) != "send" || waylandString(sourceEvents[0].signature) != "sh" || waylandString(sourceEvents[1].name) != "cancelled" {
		t.Fatalf("source events = %+v", sourceEvents)
	}

	wlr := buildWaylandDataControlProtocol("zwlr_data_control", 2, 2, nil)
	if wlr.manager.version != 2 || wlr.device.version != 2 {
		t.Fatalf("wlr versions = %d/%d, want 2/2", wlr.manager.version, wlr.device.version)
	}
	if got := waylandString(wlr.manager.name); got != "zwlr_data_control_manager_v1" {
		t.Fatalf("wlr manager name = %q", got)
	}
}
