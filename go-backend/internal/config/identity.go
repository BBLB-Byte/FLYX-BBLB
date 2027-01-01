package config

import "os"

// IdentityEnv returns the new FLYX-BBLB setting and optionally falls back to
// legacy aliases. An explicitly empty primary value overrides any fallback.
func IdentityEnv(name string, legacy ...string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	for _, key := range legacy {
		if value, ok := os.LookupEnv(key); ok {
			return value
		}
	}
	return ""
}
