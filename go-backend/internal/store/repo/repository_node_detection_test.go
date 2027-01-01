package repo

import (
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
)

func TestFillNodeDetectedAddressesOnlyFillsBlanks(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "detect.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })

	node := model.Node{Name: "auto", Secret: "secret", Port: "1000-65535", Status: 0, CreatedTime: 1}
	if err := r.DB().Create(&node).Error; err != nil {
		t.Fatal(err)
	}

	if err := r.FillNodeDetectedAddresses(node.ID, "203.0.113.10", "2001:db8::10", "Node.Example.com"); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetNodeByID(node.ID)
	if err != nil || got == nil {
		t.Fatalf("get node: %v", err)
	}
	if got.ServerIP != "203.0.113.10" || got.ServerIPV4.String != "203.0.113.10" || got.ServerIPV6.String != "2001:db8::10" || got.ServerHost.String != "node.example.com" {
		t.Fatalf("unexpected detected addresses: %+v", got)
	}

	// Addresses entered manually (or detected earlier) are never overwritten.
	if err := r.FillNodeDetectedAddresses(node.ID, "198.51.100.20", "2001:db8::20", "other.example.com"); err != nil {
		t.Fatal(err)
	}
	got, _ = r.GetNodeByID(node.ID)
	if got.ServerIP != "203.0.113.10" || got.ServerIPV4.String != "203.0.113.10" || got.ServerIPV6.String != "2001:db8::10" || got.ServerHost.String != "node.example.com" {
		t.Fatalf("detected values were overwritten: %+v", got)
	}
}
