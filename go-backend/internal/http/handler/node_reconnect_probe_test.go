package handler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestReconnectWorkerCoalescesBurstsAndRefreshesNodeLatency(t *testing.T) {
	h, r := setupLatencyHandler(t, `[{"name":"A","host":"a.example.com","port":80,"enabled":true}]`)
	node := mustCreateRelayNode(t, r, "reconnected", "198.51.100.1")
	queue := newNodeReconnectProbeQueue()
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	var count atomic.Int32
	stubLatencyPing(t, func(nodeID int64, host string) (map[string]interface{}, error) {
		if nodeID != node || host != "a.example.com" {
			t.Errorf("unexpected probe: node=%d host=%s", nodeID, host)
		}
		n := count.Add(1)
		started <- struct{}{}
		if n == 1 {
			<-release
		}
		return okPing(12), nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.runNodeReconnectProbes(ctx, queue, 10*time.Millisecond)
	}()
	defer func() {
		cancel()
		select {
		case <-release:
		default:
			close(release)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("reconnect worker did not stop")
		}
	}()
	wait := func() {
		t.Helper()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("reconnect did not trigger latency probe")
		}
	}
	for i := 0; i < 100; i++ {
		queue.add(node)
	}
	wait()
	for i := 0; i < 100; i++ {
		queue.add(node)
	}
	close(release)
	wait()
	select {
	case <-started:
		t.Fatal("duplicate reconnect probe")
	case <-time.After(40 * time.Millisecond):
	}
	cancel()
	<-done
	got, ok := h.nodeLatency.get(node)
	if !ok || !got.OK || got.LatencyMs != 12 || count.Load() != 2 {
		t.Fatalf("latency=%+v ok=%v probes=%d", got, ok, count.Load())
	}
}
