package handler

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

var (
	forwardIPv4HostPattern          = regexp.MustCompile(`^(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)$`)
	forwardHostnamePattern          = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?)*$`)
	forwardNumericDottedHostPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)+$`)
	forwardPortPattern              = regexp.MustCompile(`^[0-9]{1,5}$`)
)

func isValidForwardTargetHost(host string) bool {
	if forwardNumericDottedHostPattern.MatchString(host) {
		return forwardIPv4HostPattern.MatchString(host)
	}
	return forwardIPv4HostPattern.MatchString(host) || forwardHostnamePattern.MatchString(host)
}

func parseForwardTargetAddress(value string) (string, int, bool) {
	address := strings.TrimSpace(value)
	if address == "" {
		return "", 0, false
	}

	var host string
	var portText string

	if strings.HasPrefix(address, "[") {
		close := strings.IndexByte(address, ']')
		if close < 0 || close+1 >= len(address) || address[close+1] != ':' {
			return "", 0, false
		}
		host = address[1:close]
		portText = address[close+2:]
		if strings.Contains(host, "%") {
			return "", 0, false
		}
		addr, err := netip.ParseAddr(host)
		if err != nil || !addr.Is6() {
			return "", 0, false
		}
	} else {
		colon := strings.LastIndexByte(address, ':')
		if colon <= 0 {
			return "", 0, false
		}
		host = address[:colon]
		portText = address[colon+1:]
		// IPv6 literals must be wrapped in brackets so the port is unambiguous.
		if strings.Contains(host, ":") || !isValidForwardTargetHost(host) {
			return "", 0, false
		}
	}

	if !forwardPortPattern.MatchString(portText) {
		return "", 0, false
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, false
	}
	return host, port, true
}

// validateForwardTargetAddresses enforces the same target grammar as the
// frontend: IPv4, hostname or bracketed IPv6 with an explicit 1-65535 port.
// A numeric dotted host must be a valid IPv4 literal and may not fall back to
// the hostname grammar (so 999.999.999.999:443 is rejected).
func validateForwardTargetAddresses(value string) error {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	})
	if len(parts) == 0 {
		return fmt.Errorf("目标地址不能为空")
	}
	for _, part := range parts {
		address := strings.TrimSpace(part)
		if _, _, ok := parseForwardTargetAddress(address); !ok {
			return fmt.Errorf("目标地址格式错误，应为 地址:端口 格式，多个地址用逗号分隔: %s", address)
		}
	}
	return nil
}
