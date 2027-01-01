package handler

import (
	"testing"
	"time"

	"go-backend/internal/auth"
)

func TestManualForwardPauseSurvivesTrafficReset(t *testing.T) {
	for _, test := range []string{"manual_reset", "monthly_reset", "same_period_control", "already_rolled"} {
		t.Run(test, func(t *testing.T) {
			router, h, r, secret := setupUsersTestRouter(t)
			adminToken, _ := auth.GenerateToken(1, "admin_user", 0, secret)
			mgr := &fakeNftablesManager{}
			h.nftablesManager = mgr
			now := time.Now().UnixMilli()
			if err := r.CreateNode("nft-node", "secret", "198.51.100.10", nil, nil, "1000-65535", nil, nil, nil, nil, nil, 0, 0, 0, now, 1, "", "", 1, 0, nil, nil, nil, nil, "nftables", nil); err != nil {
				t.Fatal(err)
			}
			nodeID := mustLastInsertID(t, r, "node")
			seedNftablesSSHConfig(t, h, nodeID)
			tid := seedTunnelForNftables(t, h, "nft-tunnel", nodeID)
			if v := postJSON(t, router, adminToken, "/api/v1/user/create", map[string]any{"user": "bob", "pwd": "secret123", "status": 1, "expTime": 0, "flowMiB": 10, "flowResetTime": 1, "num": 2, "tunnelIds": []int64{tid}}); v.Code != 0 {
				t.Fatal(v)
			}
			bob, err := r.GetUserByUsername("bob")
			if err != nil || bob == nil {
				t.Fatal(err)
			}
			id, err := r.CreateForwardTx(bob.ID, "bob", "forward", tid, "203.0.113.15:8080", "fifo", now, 1, []int64{nodeID}, 20000, "", 0, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := h.syncNftablesNode(nodeID); err != nil {
				t.Fatal(err)
			}
			if test == "already_rolled" {
				// Traffic uploads can reset the counters before the scheduled job.
				if err := r.RollMonthlyFlows(time.Now()); err != nil {
					t.Fatal(err)
				}
				if err := r.DB().Exec(`UPDATE "user" SET in_flow = ? WHERE id = ?`, 10<<20, bob.ID).Error; err != nil {
					t.Fatal(err)
				}
				h.enforceUserForwardFlowLimit(bob.ID)
				if !mgr.blocked[20000] {
					t.Fatal("quota did not pause forward")
				}
				next := time.Now().AddDate(0, 1, 1)
				if err := r.RollMonthlyFlows(next); err != nil {
					t.Fatal(err)
				}
				h.runResetAndExpiryJob(next)
				if mgr.blocked[20000] || mustQueryInt(t, r, "SELECT status FROM forward WHERE id = ?", id) != 1 {
					t.Fatal("quota pause survived reset")
				}
				return
			}
			if v := postJSON(t, router, adminToken, "/api/v1/forward/pause", map[string]any{"id": id}); v.Code != 0 {
				t.Fatal(v)
			}
			getstatus := func() int {
				f, err := h.getForwardRecord(id)
				if err != nil || f == nil {
					t.Fatal(err)
				}
				return f.Status
			}
			if !mgr.blocked[20000] || getstatus() != 0 {
				t.Fatal("not paused")
			}
			h.runResetAndExpiryJob(time.Now())
			if test == "manual_reset" {
				if v := postJSON(t, router, adminToken, "/api/v1/user/reset", map[string]any{"id": bob.ID}); v.Code != 0 {
					t.Fatal(v)
				}
			} else if test == "monthly_reset" {
				h.runResetAndExpiryJob(time.Now().AddDate(0, 1, 1))
			}
			if !mgr.blocked[20000] || getstatus() != 0 {
				t.Error("manual pause undone")
			}
		})
	}
}
