package main

import (
	"net"
	"testing"
)

func TestIPMap4Addresses(t *testing.T) {
	validISP := map[string]bool{"联通": true, "移动": true, "电信": true}
	for addr, info := range IPMap {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			t.Errorf("bad key %q: %v", addr, err)
			continue
		}
		if port != "80" {
			t.Errorf("%s: port=%q, want 80", addr, port)
		}
		ip := net.ParseIP(host)
		if ip == nil || ip.To4() == nil {
			t.Errorf("%s: not an IPv4 address", addr)
		}
		if info.Version != "4" {
			t.Errorf("%s: Version=%q, want 4", addr, info.Version)
		}
		if !validISP[info.ISP] {
			t.Errorf("%s: unsupported ISP %q", addr, info.ISP)
		}
	}
}
