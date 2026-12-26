package collector

import (
	"context"
	"testing"
	"time"
)

// TestParseAttributionMode covers the flag's value set at its edges: the three
// members, the empty string (the zero value, which takes the default rather
// than failing), and a typo that must fail loudly with all three spellings
// named rather than fall back.
func TestParseAttributionMode(t *testing.T) {
	cases := []struct {
		in   string
		want AttributionMode
		err  bool
	}{
		{"", DefaultAttributionMode, false},
		{"off", AttributionOff, false},
		{"cloudsql", AttributionCloudSQL, false},
		{"pgbouncer", AttributionPgbouncer, false},
		{"poucbouncer", "", true},
		{"Off", "", true}, // the set is lowercase; a capitalisation is a typo
	}
	for _, tc := range cases {
		got, err := ParseAttributionMode(tc.in)
		if tc.err {
			if err == nil {
				t.Errorf("ParseAttributionMode(%q) = %q, nil; want an error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseAttributionMode(%q) = err %v; want nil", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseAttributionMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestApplyClientAttribution is R6.4's rule as a table: one mode per branch,
// the matched and unmatched join cases, and the two rows that must not be
// confused — a client row whose Link is empty (never matches) and one whose
// Addr is empty (matches, but has nothing to attribute to).
//
// The pooler's own address is 10.42.1.21 throughout: that is the value
// pg_stat_activity.client_addr carries for a pooled backend, and the test
// session's raw address is exactly that, so "unchanged" and "changed" are
// distinguishable rather than both being some other string.
//
// The cloudsql rows expect the literal "local", not the LocalClientAddress
// constant (S456): a case whose expected value is the same constant the
// branch returns compares the constant against itself, and flipping the
// constant's value then leaves this package green. The expected value has to
// be a string this package does not define, or the test cannot fail on the one
// thing it exists to pin.
func TestApplyClientAttribution(t *testing.T) {
	const poolerAddr = "10.42.1.21"
	clients := []Client{
		{Addr: "192.168.5.9", Link: poolerAddr},
		{Addr: "", Link: poolerAddr},     // no address to attribute to
		{Addr: "192.168.5.10", Link: ""}, // no link: never matches
	}

	cases := []struct {
		name     string
		mode     AttributionMode
		raw      string
		clients  []Client
		wantAddr string
		wantChg  bool
	}{
		{"pgbouncer, matched", AttributionPgbouncer, poolerAddr, clients, "192.168.5.9", true},
		{"pgbouncer, matched row has no addr", AttributionPgbouncer, poolerAddr, clients[1:2], poolerAddr, false},
		{"pgbouncer, unmatched", AttributionPgbouncer, poolerAddr, clients[2:], poolerAddr, false},
		{"pgbouncer, no clients at all", AttributionPgbouncer, poolerAddr, nil, poolerAddr, false},
		{"cloudsql, replaces the pooler address", AttributionCloudSQL, poolerAddr, clients, "local", true},
		{"cloudsql, replaces even with no match", AttributionCloudSQL, poolerAddr, nil, "local", true},
		{"cloudsql, a non-pooler address still renders local", AttributionCloudSQL, "10.1.2.3", clients, "local", true},
		{"off, unchanged", AttributionOff, poolerAddr, clients, poolerAddr, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, chg := ApplyClientAttribution(tc.mode, tc.raw, tc.clients)
			if got != tc.wantAddr || chg != tc.wantChg {
				t.Errorf("ApplyClientAttribution(%q, %q, %d clients) = (%q, %v), want (%q, %v)",
					tc.mode, tc.raw, len(tc.clients), got, chg, tc.wantAddr, tc.wantChg)
			}
		})
	}
}

// onePooledClient is the row the cache tests serve: a client at 192.168.5.9
// linked to the pooler address the fixture's target sits on.
func onePooledClient() []Row {
	return []Row{clientsRowFromTable(map[string]string{
		"addr":       "192.168.5.9",
		"link":       "10.42.1.21:5432",
		"local_addr": "10.42.1.21",
	})}
}

// TestCollectStoresAndLatestClientsServes is the cache R6.4's consumers read:
// one Collect fills one entry, and LatestClients serves it without asking the
// opener again.
func TestCollectStoresAndLatestClientsServes(t *testing.T) {
	c, opener, _ := poolerClientsFixture(onePooledClient())
	tgt := poolerClientsTarget()

	if _, err := c.Collect(context.Background(), tgt); err != nil {
		t.Fatalf("Collect = %v, want nil", err)
	}
	rounds := opener.calls
	clients, fresh, err := c.LatestClients(context.Background(), tgt)
	if err != nil {
		t.Fatalf("LatestClients = %v, want nil (cache hit, no round)", err)
	}
	if !fresh {
		t.Error("LatestClients fresh = false, want true (the Collect just filled the entry)")
	}
	if len(clients) != 1 || clients[0].Addr != "192.168.5.9" {
		t.Errorf("LatestClients = %+v, want the round's one client", clients)
	}
	if opener.calls != rounds {
		t.Errorf("opener began %d times, want %d (the hit path must not open)", opener.calls, rounds)
	}
}

// TestLatestClientsMissReadsInline covers the miss path: no entry means one
// inline round, and the result refreshes the entry so the next call is a hit.
func TestLatestClientsMissReadsInline(t *testing.T) {
	c, opener, _ := poolerClientsFixture(onePooledClient())
	tgt := poolerClientsTarget()

	clients, fresh, err := c.LatestClients(context.Background(), tgt)
	if err != nil {
		t.Fatalf("LatestClients = %v, want nil (inline read)", err)
	}
	if !fresh {
		t.Error("LatestClients fresh = false, want true (the inline read succeeded)")
	}
	if len(clients) != 1 || clients[0].Addr != "192.168.5.9" {
		t.Errorf("LatestClients = %+v, want the inline round's one client", clients)
	}
	if opener.calls != 1 {
		t.Errorf("opener began %d times, want 1 (the miss is one inline round)", opener.calls)
	}
	// The second call is now a hit: the opener's begin count does not move.
	if _, _, err := c.LatestClients(context.Background(), tgt); err != nil {
		t.Fatalf("second LatestClients = %v, want nil", err)
	}
	if opener.calls != 1 {
		t.Errorf("opener began %d times after the hit, want 1", opener.calls)
	}
}

// TestLatestClientsStaleEntryReadsInline pins the staleness rule: an entry
// older than DefaultClientsStale is not served, and the inline read replaces
// it. The clock is the entry's own `at`, moved backwards by hand — the cache
// stores the instant, so the test writes the past rather than sleeping.
func TestLatestClientsStaleEntryReadsInline(t *testing.T) {
	c, _, _ := poolerClientsFixture(onePooledClient())
	tgt := poolerClientsTarget()
	key := tgt.Key()

	if _, err := c.Collect(context.Background(), tgt); err != nil {
		t.Fatalf("Collect = %v, want nil", err)
	}
	c.cache.mu.Lock()
	snap := c.cache.byT[key]
	snap.at = time.Now().Add(-DefaultClientsStale - time.Second)
	c.cache.byT[key] = snap
	c.cache.mu.Unlock()

	if _, fresh := c.cache.fresh(key, DefaultClientsStale); fresh {
		t.Error("fresh(stale) = true, want false")
	}
	if _, fresh, err := c.LatestClients(context.Background(), tgt); err != nil || !fresh {
		t.Errorf("LatestClients on a stale entry = (fresh %v, err %v), want (true, nil)", fresh, err)
	}
}
