package api

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func newTestPortProxyManager(t *testing.T) *PortProxyManager {
	t.Helper()
	m := &PortProxyManager{entries: make(map[string]*portProxyEntry), used: make(map[int]bool)}
	t.Cleanup(func() {
		m.mu.Lock()
		containers := make(map[string]bool)
		for _, e := range m.entries {
			containers[e.containerName] = true
		}
		m.mu.Unlock()
		for name := range containers {
			m.StopAllForContainer(name)
		}
	})
	return m
}

func withPortProxyLookups(t *testing.T, check func(string) error) {
	t.Helper()
	prevCheck, prevDialID := portProxySessionCheck, portProxyDialID
	portProxySessionCheck = check
	portProxyDialID = func(name string) string { return name }
	t.Cleanup(func() { portProxySessionCheck, portProxyDialID = prevCheck, prevDialID })
}

func TestPortProxyStartProxySessionCheckFailure(t *testing.T) {
	withPortProxyLookups(t, func(string) error { return errors.New("session is not running") })
	m := newTestPortProxyManager(t)

	if _, err := m.StartProxy("astn-sess-down", 3000); err == nil {
		t.Fatal("StartProxy succeeded for a session that is not running")
	}
	if hp := m.GetHostPort("astn-sess-down", 3000); hp != 0 {
		t.Fatalf("GetHostPort = %d after a failed start, want 0", hp)
	}
	if len(m.used) != 0 {
		t.Fatalf("a failed start reserved host ports: %v", m.used)
	}
}

func TestPortProxyStartProxyDoesNotHoldLockDuringSessionCheck(t *testing.T) {
	slowEntered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseSlow := func() { releaseOnce.Do(func() { close(release) }) }
	withPortProxyLookups(t, func(name string) error {
		if name == "astn-sess-slow" {
			close(slowEntered)
			<-release
		}
		return nil
	})
	m := newTestPortProxyManager(t)

	var running sync.WaitGroup
	// Runs before the manager and hook cleanups, so no goroutine outlives them.
	t.Cleanup(func() {
		releaseSlow()
		running.Wait()
	})

	slowErr := make(chan error, 1)
	running.Go(func() {
		_, err := m.StartProxy("astn-sess-slow", 3000)
		slowErr <- err
	})
	<-slowEntered

	fastErr := make(chan error, 1)
	running.Go(func() {
		_, err := m.StartProxy("astn-sess-fast", 3000)
		if err == nil {
			m.ListForContainer("astn-sess-fast")
			m.StopAllForContainer("astn-sess-other")
		}
		fastErr <- err
	})
	select {
	case err := <-fastErr:
		if err != nil {
			t.Fatalf("StartProxy for another container: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("proxy operations for another container waited for a slow session check")
	}

	releaseSlow()
	if err := <-slowErr; err != nil {
		t.Fatalf("slow StartProxy: %v", err)
	}
	if a, b := m.GetHostPort("astn-sess-slow", 3000), m.GetHostPort("astn-sess-fast", 3000); a == 0 || b == 0 || a == b {
		t.Fatalf("host ports = %d and %d, want two distinct allocated ports", a, b)
	}
}

func TestPortProxyStartProxyConcurrentSameKey(t *testing.T) {
	withPortProxyLookups(t, func(string) error { return nil })
	m := newTestPortProxyManager(t)

	const callers = 8
	ports := make([]int, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ports[i], errs[i] = m.StartProxy("astn-sess-a", 3000)
		}()
	}
	wg.Wait()

	for i := range callers {
		if errs[i] != nil {
			t.Fatalf("caller %d: %v", i, errs[i])
		}
		if ports[i] != ports[0] {
			t.Fatalf("callers got different host ports: %v", ports)
		}
	}
	m.mu.Lock()
	entries, used := len(m.entries), len(m.used)
	m.mu.Unlock()
	if entries != 1 || used != 1 {
		t.Fatalf("entries = %d, used ports = %d, want 1 and 1", entries, used)
	}
}
