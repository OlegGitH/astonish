package api

import (
	"fmt"
	"net"
	"testing"
	"time"
)

func TestPortProxyListenInRangeHoldsPort(t *testing.T) {
	m := &PortProxyManager{entries: make(map[string]*portProxyEntry), used: make(map[int]bool)}

	ln, port, err := m.listenInRange()
	if err != nil {
		t.Fatalf("listenInRange: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	if port < portRangeStart || port >= portRangeEnd {
		t.Fatalf("port %d outside range %d-%d", port, portRangeStart, portRangeEnd-1)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	if ln.Addr().String() != addr {
		t.Fatalf("listener address = %s, want %s", ln.Addr(), addr)
	}

	// The port stays bound until the caller serves on it: nothing else can take it.
	if other, err := net.Listen("tcp", addr); err == nil {
		_ = other.Close()
		t.Fatalf("port %d could be bound again after listenInRange returned it", port)
	}
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial returned port: %v", err)
	}
	_ = conn.Close()

	// A port held by another listener is skipped.
	ln2, port2, err := m.listenInRange()
	if err != nil {
		t.Fatalf("second listenInRange: %v", err)
	}
	t.Cleanup(func() { _ = ln2.Close() })
	if port2 == port {
		t.Fatalf("second call returned port %d, which is still held", port)
	}

	// A port the manager already uses is skipped even when it is free.
	_ = ln2.Close()
	m.used[port2] = true
	ln3, port3, err := m.listenInRange()
	if err != nil {
		t.Fatalf("third listenInRange: %v", err)
	}
	t.Cleanup(func() { _ = ln3.Close() })
	if port3 == port || port3 == port2 {
		t.Fatalf("third call returned port %d, want one not held or used (held %d, used %d)", port3, port, port2)
	}
}
