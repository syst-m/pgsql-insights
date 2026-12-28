// instance_status.go is the S4 reader R5.9's row was open on: the HTTPS GET on
// :8000/pg/status that SourceInstanceStatus (collector.go:108) has declared since
// Phase 2 and that no file implemented until this one. §3.2's S4 row
// (docs/requirements/architecture.md:57) names the read and its contract —
// "GET https://<pod>:8000/pg/status (HTTPS always, measured)", unauthenticated,
// returning "postgres.PodStatus: 27 verified fields incl. replicationInfo[],
// replicationSlotsInfo[], lastFailedWAL, isPodReady, pendingRestart,
// instanceArch". The live-probe measurement is docs/research/live-probe.md §4:
// the endpoint answers https and refuses http ("Client sent an HTTP request to
// an HTTPS server"), so the address this file fetches is built by
// kube.StatusURL's port-table row (internal/kube/transport.go's 8000 entry,
// ProtocolHTTPS fixed) and never by hand — a collector that probed
// http://pod:8000 would report a live endpoint as down, which is R1.10's
// per-port-table-as-data rule applied to this collector's one read.
//
// # What this collector produces, and the one thing it produces
//
// The S4 half of EventBackup. sink.go's class definition is "the Cluster CR's
// backup status and S4's lastFailedWAL, which together are what the row means by
// 'backup outcomes'", and the CR half is inventory.go's: two events per round
// from status.lastSuccessfulBackup and status.lastFailedBackup. This file is
// the other half, one event per pod per round: when the payload's lastFailedWAL
// is non-empty and lastFailedWALTime parses, the pod's archiving anomaly is an
// EventBackup whose At is lastFailedWALTime and whose Subject is the pod. The
// live-probe capture that motivated the class is testdata/pg-status's
// rev-proxy-pg-2 document — lastFailedWAL "00000004.history" on a cluster whose
// CR reports healthy, the "class of finding the product exists to surface"
// live-probe.md §4 names — and the fixture test runs the decode against all
// three captured documents, including the single-instance one where the key is
// absent and lastFailedWALTime reads "-infinity".
//
// The not-known rule binds twice here, in the order the fields appear: no
// lastFailedWAL means no event even when a time is present (the cookbook
// capture: the key is absent, the time is "-infinity", and the honest answer is
// an empty round), and a lastFailedWAL with no parseable lastFailedWALTime is
// omitted rather than stamped — sink.go's rule that "a collector that cannot
// read a real time omits the event instead of stamping it", because a zero At
// sorts the entry to the Unix epoch rather than to when the WAL failed.
//
// Like every other event producer in the tree this collector reports its
// derivable set whole each round: the payload carries the current lastFailedWAL,
// not a change log, so an anomaly stays on the timeline for as long as the field
// carries its value and leaves when the field clears. That is the replace-semantics
// bucket sink.go's PublishEvents docblock describes ("the k8s-events collector
// owns its window and reports the whole of it each round"), and it needs no
// window here — the window belongs to a source that accumulates, and this one
// answers "what does the pod report now".
//
// # What this collector deliberately does not produce
//
//   - No samples. The payload's other fields are not a metric family: R9.7's
//     export set is R5.2's families and R2.4's matrix numerics, and no
//     requirement names a pgsi_ series over isPodReady or pendingRestart. A
//     collector that emitted Samples here would be emitting a name the naming
//     table has no row for, which is the R2.1/SourceID rule applied to metric
//     names. Result.Samples stays nil, exactly as events.go's does.
//   - No replicationInfo[]/replicationSlotsInfo[] decode. Those arrays are
//     R5.5's topology source, Phase 7's row, and its producer is A3's to rule on
//     (docs/implementation/phases/phase-7.md names the row's open state and the
//     two pathspecs it spans). This file establishes the S4 transport — fetch,
//     scheme, decode seam, target shape — that the R5.5 work extends, and stops
//     at the event half R5.9's row is open on.
//
// # The name
//
// "instance-status" is not one of §3.3's fourteen rows, and the naming authority
// rule (registry.go's one-name-one-collector comment, and events.go's k8s-events
// docblock for the pattern) takes names from the schedule table. The precedent
// this name follows is the pooler row's: §3.3's single pooler row was ruled into
// two collectors (pooler and pooler-clients) because R6.4's attribution needed a
// second schedulable unit, and the second name was derived from what the read is
// rather than from the row. Here R5.9's row needs an S4 read §3.3 has no row for,
// and the name is derived the same way — from SourceInstanceStatus, which has
// named the read since Phase 2 — with the derivation flagged for A3 rather than
// buried: if the schedule table gains an instance-status row (or R5.5's reader
// lands first and claims the name), this const is the one place the string lives.
//
// R5.9 is a Phase 8 row (requirements.md's §7.2 row for Phase 8) built in the
// Phase 2-era collector package, which is R7.2's general rule applied a third
// time — R5.9's own marking note forbids any phase table from marking the row
// before Phase 8 runs, and this file marks nothing by existing.
package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// CollectorInstanceStatus is this collector's name: the string R2.3's
// --interval.instance-status and --disable-collector=instance-status address,
// and the `collector` label on the registry's bookkeeping. See the file header
// for why the name is derived from the source id rather than from §3.3.
const CollectorInstanceStatus = "instance-status"

// InstanceStatusInterval is the round interval: DefaultInterval, 60 s.
//
// §3.3 has no row for this collector, so there is no declared interval to copy —
// the same situation events.go:49-58 argues for k8s-events, whose row reads
// "watch" and has no duration either. The nearest §3.3 authority is the
// replication row's 60 s, which is the row that names S4 as its preferred
// source, and the read this file performs is cheaper than the replication
// collector's SQL: one unauthenticated HTTPS GET, no connection slot. 60 s is
// the value that keeps the S4 read on the schedule's default period rather than
// inventing a faster one for a field that changes when archiving fails.
const InstanceStatusInterval = DefaultInterval

// InstanceStatusFetch performs one HTTP GET against a pod's :8000/pg/status
// endpoint and reports the status line and the body.
//
// The fourth named fetch type in the package, for the convention the other three
// state (pooler.go's MetricsFetch, events.go's EventsFetch, inventory.go's
// ClusterStatusFetch): one named type per collector's read. The signature differs
// from those three on purpose — they take a URL, this one takes the whole Target —
// and the difference is the defect this seam was built around, recorded here so
// the next reader does not "simplify" it back.
//
// Three transport facts belong to this seam and not to the call site:
//
//   - A direct GET against a pod IP on this port cannot verify the certificate,
//     and never could: CNPG's instance server certificate is issued for DNS
//     names, and on the reference cluster it carries no IP SANs at all, so every
//     https://<podIP>:8000 address is unverifiable by hostname. The verified
//     transport for 8000 is therefore pods/proxy, where the API server presents
//     its own certificate.
//   - A seam that carries a URL and nothing else (the other three collectors'
//     shape) cannot build the pods/proxy path — it needs the pod's namespace and
//     name, and it cannot reach them. That is why this collector's wiring used to
//     be kube.Client.GetDirect, which has no fallback: every S4 round failed on
//     the certificate error above, structurally, on every cluster. The shape is
//     not a style choice the call site can swap: kube.Client.Get takes a
//     kube.Target (Namespace, Pod, Port, Scheme, Path, DirectURL), and no adapter
//     at the call site can manufacture a namespace/pod the fetch never sees.
//   - So the seam carries the Target, and cmd/pgsi's newRegistry wires it through
//     its instanceStatusFetch adapter: a small function in the composition root
//     that reads Namespace/Pod/Address out of the Target it is handed and calls
//     kube.Client.Get, the method that does direct-then-pods/proxy. scheduler.Run pairs a collector with a
//     target only when both name the same Source (SourceInstanceStatus), so the
//     Target this seam receives is always an S4 one — the pod identity is there by
//     construction, and the adapter's empty-identity error below is the guard for
//     the test and mis-wiring case, not for a reachable production shape.
//
// Get's selection costs one failed TLS handshake per :8000 target per round on a
// cluster where the direct attempt cannot verify (the cost kube.Client.Get's own
// docblock prices), and --use-proxy=true buys it away. The failure-isolation
// rule still stands behind the seam — an error is recorded in
// pgsi_collector_collection_errors_total for the one target and never blocks the
// others — but the wiring no longer guarantees that every round lands in that
// bucket, which is the difference between a recorded deviation and a fix.
type InstanceStatusFetch func(ctx context.Context, tgt Target) (status int, body []byte, err error)

// reasonLastFailedWAL is the S4 backup event's machine name.
//
// inventory.go's reason block argues the convention the three CR-side reasons
// follow ("the source's own casing in each case"), and the S4 half follows it:
// the name is the field the class definition quotes — sink.go's "S4's
// lastFailedWAL" — in the payload's own CamelCase, so a timeline filtered on
// reason=LastFailedWAL gets exactly this collector's half of the class and none
// of inventory.go's BackupSucceeded/BackupFailed pair.
const reasonLastFailedWAL = "LastFailedWAL"

// podStatus is the slice of the postgres.PodStatus document this collector reads.
//
// A local struct for the same reason inventory.go's clusterCR is: the CNPG API
// types are not in go.mod, and the payload's other 24 fields (replicationInfo[],
// isPodReady, pendingRestart, the LSNs) have no consumer in this file — see the
// file header's second bullet for why decoding them here would be dead weight
// rather than preparation. The pod name is read from the payload's own
// pod.metadata.name because the event's Subject should be what the instance
// manager reports about itself, with the target's Pod as the fallback when the
// document carries no name (a malformed body that still parses).
type podStatus struct {
	Pod struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	} `json:"pod"`
	// LastFailedWAL is the WAL segment the instance manager last failed to
	// archive; empty or absent means no recorded failure (the cookbook capture).
	LastFailedWAL string `json:"lastFailedWAL"`
	// LastFailedWALTime is when that failure was last seen. The wire form is an
	// RFC3339 instant, with "-infinity" PostgreSQL's `neginfinity` — the value an
	// unset timestamptz column serialises to, not the value a Go zero time
	// marshals to (a zero time marshals to "0001-01-01T00:00:00Z", and
	// time.Parse(time.RFC3339, "-infinity") fails) — which parseEventTime
	// refuses, the not-known rule doing its job on the one capture in the fixture
	// set that carries it.
	LastFailedWALTime string `json:"lastFailedWALTime"`
}

// InstanceStatusCollector is R5.9's S4 collector: one /pg/status document in,
// the lastFailedWAL half of EventBackup out.
type InstanceStatusCollector struct {
	fetch InstanceStatusFetch
	desc  Descriptor
}

// NewInstanceStatusCollector builds the S4 collector on top of a fetch func.
//
// No config struct, where events.go and pooler.go each carry one: the event's At
// comes from the payload, not from a clock (no Now), and the derivable-set
// replace semantics above need no window or cap (no Window, no MaxEvents). A
// nil fetch is an error for pooler.go's reason, verbatim applicable: there is
// nothing to default it to, and a collector with no way to issue its one read is
// a collector whose every round fails at run time.
func NewInstanceStatusCollector(fetch InstanceStatusFetch) (*InstanceStatusCollector, error) {
	if fetch == nil {
		return nil, fmt.Errorf("collector %s: InstanceStatusFetch is required (an instance-status collector with no fetch cannot produce an event)", CollectorInstanceStatus)
	}
	c := &InstanceStatusCollector{fetch: fetch}
	c.desc = Descriptor{
		Name:     CollectorInstanceStatus,
		Interval: InstanceStatusInterval,
		Source:   SourceInstanceStatus,
		// CostCheap: the class's own definition enumerates this collector —
		// "an HTTP GET on a metrics or status endpoint (S3, S4, S5)" — and the
		// read is one unauthenticated GET with no connection slot.
		Cost: CostCheap,
		// AppliesTo nil = AllMajors. The instance manager's status document does
		// not vary by PostgreSQL major in any field this file reads, and the
		// target carries the cluster's major, which the read does not consult.
		AppliesTo: nil,
		// Timeout unset: R2.1's 10 s default, per Descriptor's rule that a
		// collector whose work is known to be cheap does not set a shorter one.
		Timeout: 0,
		// Empty by design: no view group, because there is no transaction.
		ViewGroups: nil,
	}
	return c, nil
}

// Descriptor returns the collector's R2.1 declaration.
func (c *InstanceStatusCollector) Descriptor() Descriptor { return c.desc }

// Collect fetches the target pod's /pg/status document and returns its
// derivable event set.
//
// Three steps — fetch, decode, project — and the interesting part at each one
// is what it refuses to invent, in the shape events.go's Collect states them.
//
// The fetch takes the whole Target, not tgt.Address: the production implementation
// (cmd/pgsi's newRegistry adapter over kube.Client.Get) needs Namespace and Pod to
// build the pods/proxy path, which is the transport this port's certificate forces
// — see InstanceStatusFetch's docblock. Address stays the error message's label
// and the test seam's assertion point; the production fetch reads it as the
// direct candidate, not as the only address.
func (c *InstanceStatusCollector) Collect(ctx context.Context, tgt Target) (Result, error) {
	status, body, err := c.fetch(ctx, tgt)
	if err != nil {
		return Result{}, fmt.Errorf("collector %s: fetch %s: %w", CollectorInstanceStatus, tgt.Address, err)
	}
	// A non-200 is an error, not an empty round, for pooler.go's reason applied
	// to a status read: an instance manager that answers 500 has not reported
	// its status, and publishing what came back anyway is the R8.7 shape in
	// collector form — a round that succeeds and is empty.
	if status != http.StatusOK {
		return Result{}, fmt.Errorf("collector %s: fetch %s: status %d, want %d",
			CollectorInstanceStatus, tgt.Address, status, http.StatusOK)
	}

	var ps podStatus
	if err := json.Unmarshal(body, &ps); err != nil {
		return Result{}, fmt.Errorf("collector %s: decode %s: %w", CollectorInstanceStatus, tgt.Address, err)
	}

	return Result{
		Events: instanceStatusEvents(ps, tgt),
		// 0, per collector.go's "A non-SQL collector reports 0". R13.1 counts
		// SQL round-trips and an HTTPS GET is not one.
		RoundTrips: 0,
	}, nil
}

// instanceStatusEvents projects one pod's status document onto the Event set
// this round reports: at most one EventBackup, and nil when the document carries
// no lastFailedWAL anomaly this file can time.
//
// It is a free function rather than a method for clusterEvents's reason — the
// projection needs nothing from the collector, which is what makes it the whole
// testable surface of the projection — and it returns nil, not an empty slice,
// for the empty answer events.go's window returns: the scheduler publishes only
// non-empty sets, and the store keeps serving the previous round's bucket.
func instanceStatusEvents(ps podStatus, tgt Target) []Event {
	// The anomaly is the field, not the time: a pod with no lastFailedWAL has no
	// story to tell even when a time rides along (the cookbook capture carries
	// lastFailedWALTime "-infinity" with no lastFailedWAL key at all, and the
	// two rules below drop it for both reasons independently).
	if ps.LastFailedWAL == "" {
		return nil
	}
	// The not-known rule, sink.go's: an event whose time cannot be read is
	// omitted rather than stamped, because a zero At sorts the entry to the Unix
	// epoch rather than to when the WAL failed.
	at, ok := parseEventTime(ps.LastFailedWALTime)
	if !ok {
		return nil
	}

	// The payload's own pod name first, the target's as the fallback: Subject is
	// "what the event is about", and for a per-instance event an empty Subject
	// would misread as a cluster-level one (sink.go's own clause on the field).
	subject := ps.Pod.Metadata.Name
	if subject == "" {
		subject = tgt.Pod
	}

	return []Event{{
		Class:   EventBackup,
		At:      at,
		Reason:  reasonLastFailedWAL,
		Subject: subject,
		Detail: fmt.Sprintf("Instance %s of cluster %s reports lastFailedWAL %s, last failed at %s",
			subject, tgt.Cluster, ps.LastFailedWAL, ps.LastFailedWALTime),
	}}
}
