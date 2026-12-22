// R10.7's Query Detail — GET /api/v1/insights/queries/{fingerprint}.
//
// queries.go and this file are the two routes R8.2's catalogue splits into a
// list and a detail, and the manifest said so out loud when the list moved up:
// "Its sibling two lines below — /api/v1/insights/queries/{fingerprint}, R10.7's
// detail route — is a separate catalogue entry and is still planned: the list and
// the detail are two routes, and landing one does not land the other." This is
// the sibling, and the line that note promised is the one this commit deletes.
//
// The body is dto.QueryDetailView: R3.2's row embedded, so the header's
// fingerprint, database and every load column are the same object the table row
// renders (one row, one shape, no second copy for the detail page to drift from),
// plus the fields R10.7 asks for and R3.2's table has no column for — user,
// firstSeen, latency, plans, planChanges.
//
// The load chart R10.7 puts on this page is not in the body, and the reason is
// dto/queries.go's own sentence: series.go's per-point set "is what lets one
// response serve both R10.6's row sparkline and R10.7's Query Detail chart", and
// a batch of one fingerprint is legal (MaxBatchFingerprints is 50). Inlining the
// array here would duplicate an answer the client can already ask for — the
// second-copy failure this project's charter exists to prevent.
//
// # Which row a fingerprint names
//
// The path has room for one fingerprint and R9.4's row identity is
// (cluster, db, user): the same normalised statement run by two roles is two
// rows in the store, which is what dto.QueryDetailView.User means by "a
// statement run by two roles is two rows in the store and two rows in the
// table, each naming its own user". queries.go answers "which row is this"
// for the list — its queryIdentity is namespace/cluster/fingerprint — so
// this route asks for the same three and cannot disagree with it.
//
// A3 ruled on which one (requirements.md R10.7). Absent `?db=` and `?user=`,
// the header names the highest-`total_exec_ms` (datname, usename) pair the
// fingerprint has in that cluster, ties broken on datname then usename.
// The two optionals name one instead, and they are R10.7's own parameter set
// rather than an R8.4 amendment: R8.4's set has `?db=` and no `?user=`.
//
// # Routing
//
// Go's mux prefers a literal over a wildcard, so /api/v1/insights/queries/series
// keeps answering R8.11's batched route and a fingerprint literally spelled
// "series" resolves to that handler instead of this one. That is the correct
// precedence — R3.4 makes fingerprints hashes, so "series" is not one — and it is
// why the two routes coexist without the detail route swallowing the series path.

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/syst-m/pgsql-insights/internal/api/dto"
)

// QueryDetailPath is R8.2's query-detail route, named once so server.go's
// registration, this handler, the tests and the document all spell it
// identically — the pattern QueriesPath, QuerySeriesPath and ClusterDetailPath
// set for their routes.
//
// The spelling is R8.2's catalogue's own (`/api/v1/insights/queries/
// {fingerprint}`) and A4's client already builds it: web/src/routes.ts:193
// carries `endpoint: "GET /api/v1/insights/queries/{fingerprint}"` for the
// query-detail page, so the const and the consumer were written against one
// string rather than each inventing one.
const QueryDetailPath = "/api/v1/insights/queries/{fingerprint}"

// ErrQueryDetailNotFound is what a source returns for a fingerprint it has no row
// for, and the only error this handler answers with 404.
//
// It is a sentinel rather than a type because the handler's decision is one bit —
// "the store answered" versus "the store has nothing" — and errors.Is over
// wrapping lets a Phase 3 store add context ("no row for 550e8400… in
// default/pg1") without changing what the client sees. dto.ErrNotFound is the
// R8.5 *code* string; this is the Go value that selects it.
var ErrQueryDetailNotFound = errors.New("no query detail for that fingerprint")

// QueryDetailSource is the read side of the query store as the detail route
// needs it: given a row's identity, the detail view of that row. It is separate
// from QueryListSource for the reason QuerySeriesSource is one — R8.2's routes
// are separate, so a store can serve one before the others rather than stubbing all three.
//
// The contract on an implementation: return ErrQueryDetailNotFound (or an error
// wrapping it) for a row with no match, and a view whose embedded QueryView
// agrees with the row the list route would have shown for the same row — the
// embedding is what makes that checkable rather than aspirational.
type QueryDetailSource interface {
	// db and user are R10.7's two optionals (requirements.md R10.7), and an empty
	// one means "no filter": the case the three required values always allowed.
	QueryDetail(ctx context.Context, namespace, cluster, fingerprint, db, user string) (dto.QueryDetailView, error)
}

// emptyQueryDetailSource is the default, and its answer is 404: a store that has
// not been built has no rows, so every fingerprint is one it has never seen.
//
// That is the detail route's version of the honesty promql.go and series.go state
// for their defaults. A 200 with a zero-value QueryDetailView would be a lie —
// the body's own fingerprint, database and latency would all be empty, which is
// a page rendering a query that does not exist — and a 503 would claim the store
// is unreadable when it is simply empty. The list route answers 200 with an empty
// page in the same situation because "no rows" is a complete answer to "what rows
// are there"; here the question names a row, and the true answer is "not that one".
type emptyQueryDetailSource struct{}

// QueryDetail implements QueryDetailSource by reporting not-found for every
// fingerprint. The message names the two optional filters when a caller sent
// them, because a miss under `?user=appuser` and a miss under no filter are
// different requests and the body is the only place the difference shows.
func (emptyQueryDetailSource) QueryDetail(
	_ context.Context, namespace, cluster, fingerprint, db, user string,
) (dto.QueryDetailView, error) {
	row := namespace + "/" + cluster + "/" + fingerprint
	if db != "" || user != "" {
		row += " db=" + db + " user=" + user
	}
	return dto.QueryDetailView{},
		fmt.Errorf("%w: %s", ErrQueryDetailNotFound, row)
}

// queryDetailSource is cfg.QueryDetail with the default applied, so a Config that
// sets nothing still serves the documented route and New needs no change — the
// querySource and querySeriesSource pattern, including the reason the accessor
// exists instead of a default inside New: the field is read at request time, so
// assigning a store after New takes effect without rebuilding the server.
func (s *Server) queryDetailSource() QueryDetailSource {
	if s.cfg.QueryDetail == nil {
		return emptyQueryDetailSource{}
	}
	return s.cfg.QueryDetail
}

// handleQueryDetail is R10.7's detail route, with the same three checks in the
// same order queries.go and cluster_detail.go use:
//
//  1. Parameters first — a request naming no fingerprint, no cluster to
//     resolve it in, or a query key this route has no parameter for is
//     malformed whether or not the store has data, and answering 503 to it
//     tells the client to retry something that will never succeed.
//  2. Readiness second, through the same Readiness /readyz answers from
//     (R8.7(i)): 503 NotReady, so a server that has not synced cannot answer 404
//     for a query it has not read yet (cluster_detail.go's comment names this
//     exact failure for the cluster routes).
//  3. Then the row, with not-found and unreadable kept as the two different
//     answers R8.5's code set exists to distinguish.
func (s *Server) handleQueryDetail(w http.ResponseWriter, r *http.Request) {
	fingerprint := strings.TrimSpace(r.PathValue("fingerprint"))
	if fingerprint == "" {
		writeErrorBody(w, http.StatusBadRequest, dto.NewError(dto.ErrInvalidRequest,
			"fingerprint is required (R10.7): the path parameter names the query this detail is for"))
		return
	}
	// namespace and cluster are query parameters here, not path segments, because
	// R8.2 spells the route with one path parameter. They are required rather
	// than optional because R3.4 makes a fingerprint canonical *within* a
	// cluster: without them the server cannot tell which cluster's statement this
	// is, and a fingerprint is not a global key.
	q := r.URL.Query()
	// The set is closed. paging.go's guard checks R8.4's parameter set and this
	// route has one parameter R8.4 does not — `user`, which R10.7's ruling adds
	// ("R8.4's uniform set governs list endpoints and already has `?db=` with no
	// `?user=`") — so it arrives as an allowance rather than as a second spelling
	// of the list. Without the guard `?user=appl` names nothing and answers 200
	// for the unfiltered row, which is the client bug the other three routes
	// reject.
	if err := rejectUnknownParams(q, "user"); err != nil {
		writeErrorBody(w, http.StatusBadRequest, dto.NewError(dto.ErrInvalidRequest, err.Error()))
		return
	}
	namespace, cluster := strings.TrimSpace(q.Get("namespace")), strings.TrimSpace(q.Get("cluster"))
	if namespace == "" || cluster == "" {
		writeErrorBody(w, http.StatusBadRequest, dto.NewError(dto.ErrInvalidRequest,
			"namespace and cluster are required (R3.4): a fingerprint is canonical within a cluster, "+
				"so the same normalised statement in two clusters is two queries"))
		return
	}
	// The two optionals, and they are filters rather than half of the key: the
	// pair (namespace, cluster, fingerprint) still names the row on its own. A
	// trimmed empty value is R10.7's no-parameter case, which is why the store
	// takes "" for both and applies the highest-total_exec_ms rule itself.
	db, user := strings.TrimSpace(q.Get("db")), strings.TrimSpace(q.Get("user"))
	if !s.readiness.Ready() {
		writeErrorBody(w, http.StatusServiceUnavailable,
			dto.NewError(dto.ErrNotReady, "discovery has not completed its first sync"))
		return
	}
	view, err := s.queryDetailSource().QueryDetail(r.Context(), namespace, cluster, fingerprint, db, user)
	switch {
	case errors.Is(err, ErrQueryDetailNotFound):
		writeErrorBody(w, http.StatusNotFound, dto.NewError(dto.ErrNotFound, err.Error()))
		return
	case err != nil:
		writeErrorBody(w, http.StatusServiceUnavailable,
			dto.NewError(dto.ErrUnavailable, fmt.Sprintf("query detail is not readable: %v", err)))
		return
	}
	// R8.2's table gives this route a bare QueryDetailView, not an envelope: the
	// envelope's job (R8.4) is to carry paging for a collection, and a single
	// object has no total, no page and no cursor to carry.
	writeJSON(w, http.StatusOK, view)
}
