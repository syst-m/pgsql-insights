// attribution.go is R6.4's mode vocabulary: the value set of cmd/pgsi's
// --pooler-attribution flag and the rule that turns a raw client address into
// the value the API plane shows for one.
//
// # Why the vocabulary lives in the collector package
//
// The same argument logs.go gives for LogSource, verbatim in its consequence: the
// flag and the code that acts on the value are two readers of one fact, and a
// cmd-side string and a collector-side string would be two spellings of it, so
// the only thing a second spelling can add is disagreement. cmd/pgsi parses
// through ParseAttributionMode, so whatever the flag accepts is by construction
// what this package knows.
//
// # What each mode means, from the requirement's own wording
//
// R6.4 is an "Attribution fix, scoped". Cloud SQL's documented answer for
// pgbouncer is to disable client-IP attribution rather than mis-attribute it —
// IPs render as `local` — and the requirement adopts that as one mode and beats
// it with the other two:
//
//   - `pgbouncer` (the default): attribution applies. The R4.1 active-session
//     list shows the client's real address, which under transaction pooling is
//     the address pgbouncer's SHOW CLIENTS maps the session's backend to —
//     pg_stat_activity.client_addr shows the pooler's address there instead,
//     and that substitution is the defect the requirement exists to remove.
//   - `cloudsql`: Google's conservative behaviour reproduced. Attribution is
//     disabled and the address renders as the literal `local`, so a page shows
//     that attribution was declined rather than showing an address that is the
//     pooler's.
//   - `off`: attribution is declined with no rendering attached. The client
//     address stays whatever the source carried — pg_stat_activity's own value,
//     pooler or otherwise — and no SHOW CLIENTS read happens for it. This is
//     R3.13's territory: --record-client-address=false already gates the stored
//     client_address dimension off, and `off` here is the same decision for the
//     live surfaces.
//
// The requirement's other two clauses are not modes and are not implemented
// here, deliberately. "Under transaction pooling a pg_stat_statements row has
// no session at all, so per-query client attribution is impossible and we do
// not claim it" and "R3.2 per-query rows carry the pooler name as their
// connection route, not a client address" are both refusals already honoured by
// the query-side shapes: the store's pg_stat_statements rows have no client
// column to attribute, and no per-query row carries an address at all.
package collector

import "fmt"

// AttributionMode is the value set of cmd/pgsi's --pooler-attribution flag
// (R6.4). A string type for the reason LogSource is one: the value set is
// closed, the flag's spellings and the code's notion of unset are one name, and
// a fourth spelling must fail at startup rather than select a fourth behaviour.
type AttributionMode string

const (
	// AttributionOff declines attribution with no rendering attached: the
	// client address stays whatever the source carried.
	AttributionOff AttributionMode = "off"
	// AttributionCloudSQL reproduces Google's conservative behaviour — the
	// address renders as the literal LocalClientAddress instead of being
	// mis-attributed to the pooler.
	AttributionCloudSQL AttributionMode = "cloudsql"
	// AttributionPgbouncer is the default and the fix itself: the real client
	// address, recovered through SHOW CLIENTS where the source shows the pooler.
	AttributionPgbouncer AttributionMode = "pgbouncer"
	// DefaultAttributionMode is R6.4's stated default, in its own words:
	// "(default `pgbouncer`, with `cloudsql` reproducing Google's conservative
	// `local` behaviour)". Named so the flag's default and this package's
	// notion of the unset value cite one place instead of each carrying the
	// literal, the DefaultLogSource pattern.
	DefaultAttributionMode = AttributionPgbouncer
)

// LocalClientAddress is the literal Cloud SQL renders where a client address
// would be, under its own conservative pgbouncer behaviour. It is a const and
// not a format string because the requirement quotes it as the value: "IPs
// render as `local`".
const LocalClientAddress = "local"

// ValidAttributionMode reports whether s is one of the three declared members.
// Same argument as ValidLogSource's: an unvalidated string becomes a
// configuration state the spec never declared, and R6.4's vocabulary is closed
// at three values.
func ValidAttributionMode(s AttributionMode) bool {
	switch s {
	case AttributionOff, AttributionCloudSQL, AttributionPgbouncer:
		return true
	}
	return false
}

// ParseAttributionMode turns a flag value into an AttributionMode, so cmd/pgsi's
// --pooler-attribution flag has exactly one place to fail.
//
// An unrecognised value is an error naming all three accepted spellings rather
// than a silent fall back to the default, ParseLogSource's reason restated: a
// typo'd --pooler-attribution=poucbouncer would otherwise read as "attribution
// works" on a cluster the operator believes is mis-attributed, and the whole
// point of R6.4 is the difference between an address that is the client's and
// an address that is the pooler's. The empty string is not a typo — it is the
// zero value of the mode, and the default is applied by the caller that knows
// it is unset, the DefaultLogSource shape.
func ParseAttributionMode(s string) (AttributionMode, error) {
	if s == "" {
		return DefaultAttributionMode, nil
	}
	m := AttributionMode(s)
	if !ValidAttributionMode(m) {
		return "", fmt.Errorf("collector: --pooler-attribution %q is not one of %q, %q or %q (R6.4's value set)",
			s, AttributionOff, AttributionCloudSQL, AttributionPgbouncer)
	}
	return m, nil
}

// ApplyClientAttribution is R6.4's rule in one function: given a session's raw
// client address (pg_stat_activity.client_addr, which for a pooled connection
// is the pooler's own address) and the client rows the pooler's SHOW CLIENTS
// mapped that backend to, return the address the API plane shows.
//
// The mapping is Client.Link, pgbouncer's "Address of server connection the
// client is paired with" — the join key pooler_clients.go's Client docblock
// names as "the field the whole collector exists to read". A session whose
// backend no client row links to (an idle-in-transaction backend between
// requests, a connection made outside the pooler, a SHOW CLIENTS round that
// raced the session's start) keeps its raw address: that address is the
// pooler's, and showing it is what the pooler genuinely is for that connection
// — the mis-attribution the requirement removes is showing it as if it were
// the client, not showing it at all.
//
// The mode decides the output, and each branch is the requirement's own clause:
//
//   - AttributionPgbouncer: the linked client's real Addr when one matched,
//     the raw address otherwise.
//   - AttributionCloudSQL: the literal `local` for every session behind a
//     pooler. The raw address here is the pooler's, and Cloud SQL's answer is
//     to render `local` rather than mis-attribute — so the mode does not
//     second-guess which rows are pooled: every row it is asked about renders
//     `local`, which is the conservative behaviour being reproduced.
//   - AttributionOff: the raw address, unchanged. Attribution is declined and
//     nothing is invented or hidden.
//
// It returns (address, changed). changed is false when the mode or the data
// left the address alone, which is what lets a caller skip a rewrite it does
// not need and a test assert that `off` really is off.
func ApplyClientAttribution(mode AttributionMode, raw string, clients []Client) (string, bool) {
	switch mode {
	case AttributionCloudSQL:
		// Cloud SQL renders `local` for every session it attributes through a
		// pooler, whether or not a client row matched: the mode's claim is
		// "this address is the pooler's, not the client's", and that claim
		// does not depend on the join having found anything.
		return LocalClientAddress, raw != LocalClientAddress
	case AttributionOff:
		return raw, false
	default: // AttributionPgbouncer, and the zero value, which is the default.
		for i := range clients {
			if clients[i].Link != "" && clients[i].Link == raw {
				if clients[i].Addr == "" {
					// A client row with the link but no address has nothing to
					// attribute to; the raw address is the honest answer.
					return raw, false
				}
				return clients[i].Addr, true
			}
		}
		return raw, false
	}
}
