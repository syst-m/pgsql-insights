// The capture this file decodes is the one the instance-manager serves on :8000
// from a CNPG 1.30.0 cluster (open-webui-pg-1, reference k3s, 2026-12-27),
// reached through the pods/proxy subresource because a direct https://<podIP>:8000
// scrape cannot verify — see internal/kube/transport.go's StatusURL docblock. It
// is the second capture of the same document the fixture set carries, and it is
// here rather than in testdata/pg-status because that directory is the
// three-document capture set the decode tests iterate over, and adding a fourth
// changes what those tests assert about the set.
//
// What it is for: the field set is the contract R1.10's 8000 row and §3.2's S4 row
// describe, and the only way to know a decode still matches the wire is a document
// from the wire. Two properties of this one are worth pinning because both are
// load-bearing elsewhere and neither is visible in the older captures:
//
//   - lastFailedWALTime carries a microsecond instant while isPodReady is false.
//     live-probe.md §4's Finding 7 names "isPodReady: false on a running primary"
//     as a second such signal, and this document is one of them: the pod is
//     Running and Ready at the Kubernetes level and the instance manager reports
//     itself not ready. That is the class of finding the product exists to
//     surface, arriving over the transport this file's package reads on.
//   - the pod sub-document is metadata-only: pod.metadata.name is set, and spec
//     and status are the empty shapes CNPG serialises. The collector reads the pod
//     name out of it, so a decode that assumed a fuller document would decode
//     nothing and report the target's Pod as the fallback.
package collector

import (
	"encoding/json"
	"testing"
)

// livePGStatus130 is the open-webui-pg-1 capture, verbatim.
const livePGStatus130 = `{"currentLsn":"26/B40021A8","systemID":"7697883149457952787","isPrimary":true,"replayPaused":false,"pendingRestart":false,"pendingRestartForDecrease":false,"isWalReceiverActive":false,"isPgRewindRunning":false,"mightBeUnavailable":false,"isArchivingWAL":true,"node":"","pod":{"metadata":{"name":"open-webui-pg-1"},"spec":{"containers":null},"status":{}},"loadedConfigurationHash":"beb25a97a2fc7b1e6cf5219e0c314816c60627109f784dbd45dbe5152708fa80","lastArchivedWAL":"0000000900000026000000B3","lastArchivedWALTime":"2026-12-27T08:03:18.7233Z","lastFailedWAL":"00000009.history","lastFailedWALTime":"2026-12-17T14:03:05.800684Z","currentWAL":"0000000900000026000000B4","timeLineID":9,"replicationInfo":[{"applicationName":"open-webui-pg-2","state":"streaming","receivedLsn":"26/B40021A8","writeLsn":"26/B40021A8","flushLsn":"26/B40021A8","replayLsn":"26/B40021A8","writeLag":"00:00:00","flushLag":"00:00:00","replayLag":"00:00:00","syncState":"async","syncPriority":"0"}],"replicationSlotsInfo":[{"slotName":"_cnpg_open_webui_pg_2","slotType":"physical","restartLsn":"26/B40021A8","walStatus":"reserved","active":true}],"executableHash":"582a4e35fb052c39d3402794de5f6602a56cdc8cc4b92ce7abbe41a51a0bbc13","instanceManagerVersion":"1.30.0","instanceArch":"amd64","isInstanceManagerUpgrading":false,"sessionID":"27543521-1b24-4bd2-8bfe-f5d6666b8c20","isPodReady":false}`

// TestPodStatusDecodesTheLiveCapture checks the collector's three decoded fields
// against a document from a live instance manager rather than against a hand-written
// literal, which is the only way a renamed wire field is caught before it reaches a
// cluster.
func TestPodStatusDecodesTheLiveCapture(t *testing.T) {
	var got podStatus
	if err := json.Unmarshal([]byte(livePGStatus130), &got); err != nil {
		t.Fatalf("decode the live capture: %v", err)
	}
	if got.Pod.Metadata.Name != "open-webui-pg-1" {
		t.Errorf("Pod.Metadata.Name = %q, want %q", got.Pod.Metadata.Name, "open-webui-pg-1")
	}
	if got.LastFailedWAL != "00000009.history" {
		t.Errorf("LastFailedWAL = %q, want %q", got.LastFailedWAL, "00000009.history")
	}
	if got.LastFailedWALTime != "2026-12-17T14:03:05.800684Z" {
		t.Errorf("LastFailedWALTime = %q, want %q", got.LastFailedWALTime, "2026-12-17T14:03:05.800684Z")
	}
}

// TestLiveCaptureIsTheFieldSetS4Names pins the document's shape to §3.2's S4 row:
// 27 top-level fields, of which the three this collector decodes are present, and
// the pod sub-document is metadata-only. A CNPG release that renames or drops one
// of them fails here rather than in a collector's error count.
func TestLiveCaptureIsTheFieldSetS4Names(t *testing.T) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(livePGStatus130), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(doc) != 27 {
		t.Errorf("top-level field count = %d, want 27 (live-probe.md §4's Finding 7)", len(doc))
	}
	for _, f := range []string{"pod", "lastFailedWAL", "lastFailedWALTime"} {
		if _, ok := doc[f]; !ok {
			t.Errorf("field %q absent from the capture; §3.2's S4 row names it", f)
		}
	}
	var pod struct {
		Metadata json.RawMessage `json:"metadata"`
		Spec     json.RawMessage `json:"spec"`
		Status   json.RawMessage `json:"status"`
	}
	if err := json.Unmarshal(doc["pod"], &pod); err != nil {
		t.Fatalf("decode the pod sub-document: %v", err)
	}
	if string(pod.Spec) != `{"containers":null}` || string(pod.Status) != `{}` {
		t.Errorf("pod.spec/pod.status = %s/%s, want the metadata-only shapes the capture carries", pod.Spec, pod.Status)
	}
}
