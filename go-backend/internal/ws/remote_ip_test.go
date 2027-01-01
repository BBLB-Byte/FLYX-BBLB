package ws

import "testing"

func TestPublicRemoteIP(t *testing.T) {
	cases := []struct {
		addr   string
		wantV4 string
		wantV6 string
	}{
		{"203.0.113.5:1234", "203.0.113.5", ""},
		{"[2001:db8::5]:1234", "", "2001:db8::5"},
		{"127.0.0.1:1234", "", ""},
		{"10.0.0.5:1234", "", ""},
		{"[::1]:1234", "", ""},
	}
	for _, tc := range cases {
		v4, v6 := publicRemoteIP(tc.addr)
		if v4 != tc.wantV4 || v6 != tc.wantV6 {
			t.Fatalf("publicRemoteIP(%q) = (%q, %q), want (%q, %q)", tc.addr, v4, v6, tc.wantV4, tc.wantV6)
		}
	}
}
