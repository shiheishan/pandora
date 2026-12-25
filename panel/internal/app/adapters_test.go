package app

import (
	"net/netip"
	"testing"
)

func TestOwnerChainAllowsMissingFallback(t *testing.T) {
	addr := netip.MustParseAddr("203.0.113.9")

	if got, source := (ownerChain{}).LookupWithSource(addr); got != "" || source != "" {
		t.Fatalf("empty owner chain = (%q, %q), want empty result", got, source)
	}
}
