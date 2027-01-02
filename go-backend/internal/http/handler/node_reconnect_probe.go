package handler

import (
	"context"
	"log"
	"sort"
	"sync"
	"time"
)

// One worker merges reconnect bursts and keeps events arriving during a
// measurement for the next round. Its context belongs to the background jobs.
type nodeReconnectProbeQueue struct {
	mu    sync.Mutex
	nodes map[int64]struct{}
	wake  chan struct{}
}

func newNodeReconnectProbeQueue() *nodeReconnectProbeQueue {
	return &nodeReconnectProbeQueue{nodes: make(map[int64]struct{}), wake: make(chan struct{}, 1)}
}

func (q *nodeReconnectProbeQueue) add(nodeID int64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.nodes[nodeID] = struct{}{}
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *nodeReconnectProbeQueue) take() []int64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	ids := sortedProbeIDs(q.nodes)
	clear(q.nodes)
	select {
	case <-q.wake:
	default:
	}
	return ids
}

func sortedProbeIDs(ids map[int64]struct{}) []int64 {
	out := make([]int64, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (h *Handler) scheduleNodeReconnectProbe(nodeID int64) {
	if nodeID <= 0 {
		return
	}
	h.jobsMu.Lock()
	defer h.jobsMu.Unlock()
	if h.jobsStarted && h.reconnectProbes != nil {
		h.reconnectProbes.add(nodeID)
	}
}

// runNodeReconnectProbes probes reconnected nodes once reconnects have been
// quiet for quiet (at most 6×quiet after the first): when the panel restarts
// and every node reconnects, that is one batch rather than one per node.
func (h *Handler) runNodeReconnectProbes(ctx context.Context, queue *nodeReconnectProbeQueue, quiet time.Duration) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-queue.wake:
		}
		deadline := time.Now().Add(6 * quiet)
		for waiting := true; waiting; {
			timer := time.NewTimer(min(quiet, time.Until(deadline)))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				waiting = false
			case <-queue.wake:
				// Another reconnect: its node is already queued; wait for
				// quiet again.
				timer.Stop()
				waiting = time.Until(deadline) > 0
			}
		}
		nodes := queue.take()
		if len(nodes) == 0 {
			continue
		}
		if err := h.runRecordedJob(jobNodeReconnectProbe, func() error {
			return h.probeReconnectedNodes(ctx, nodes)
		}); err != nil && ctx.Err() == nil {
			log.Printf("node reconnect probe failed nodes=%v err=%v", nodes, err)
		}
	}
}

func (h *Handler) probeReconnectedNodes(ctx context.Context, nodes []int64) error {
	if len(nodes) == 0 {
		return nil // Empty IDs mean "all" to the probe functions.
	}
	if _, err := h.probeNodeLatency(ctx, nodes); err != nil {
		return err
	}
	if ctx.Err() == nil {
		log.Printf("node reconnect probe complete nodes=%v", nodes)
	}
	return ctx.Err()
}
