package state

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore("boot-a", []Domain{Lifecycle, Runtime, Display, Security})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestInitialSnapshotDoesNotInferHardwareReadiness(t *testing.T) {
	s := newTestStore(t)
	snapshot := s.Snapshot()
	if snapshot.SchemaVersion != 1 || snapshot.Overall != AwaitingHardware {
		t.Fatalf("initial snapshot = %#v", snapshot)
	}
	if got := snapshot.Domains[Display]; got.State != "unknown" || got.ReasonCode != "unobserved" {
		t.Fatalf("display snapshot = %#v", got)
	}
}

func TestSnapshotJSONUsesVersionedStableCodes(t *testing.T) {
	encoded, err := json.Marshal(newTestStore(t).Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	jsonText := string(encoded)
	for _, field := range []string{`"schema_version":1`, `"overall":"awaiting_hardware"`, `"runtime_target"`, `"state":"unknown"`, `"reason_code":"unobserved"`} {
		if !strings.Contains(jsonText, field) {
			t.Errorf("snapshot JSON %s lacks %s", jsonText, field)
		}
	}
	if strings.Contains(jsonText, `"readiness"`) {
		t.Fatalf("internal aggregation data leaked into JSON: %s", jsonText)
	}
}

func TestReadinessUsesContractPrecedence(t *testing.T) {
	tests := []struct {
		readiness Readiness
		want      Readiness
	}{
		{Ready, Ready},
		{Degraded, Degraded},
		{AwaitingHardware, AwaitingHardware},
		{Blocked, Blocked},
	}
	for i, tt := range tests {
		s := newTestStore(t)
		states := []Code{"running", "ready", "usable", "valid"}
		for n, domain := range []Domain{Lifecycle, Runtime, Display, Security} {
			readiness := Ready
			if n == i {
				readiness = tt.readiness
			}
			if err := s.Apply(Event{BootID: "boot-a", Sequence: uint64(n + 1), Domain: domain, From: "unknown", To: states[n], ReasonCode: "observed", Readiness: readiness, Generation: 1}); err != nil {
				t.Fatalf("apply domain %s: %v", domain, err)
			}
		}
		if got := s.Snapshot().Overall; got != tt.want {
			t.Errorf("readiness %q produced %q, want %q", tt.readiness, got, tt.want)
		}
	}
}

func TestApplyIsIdempotentAndRejectsConflictingSequence(t *testing.T) {
	s := newTestStore(t)
	event := Event{BootID: "boot-a", Sequence: 1, Domain: Lifecycle, From: "unknown", To: "running", ReasonCode: "started", Readiness: Ready}
	if err := s.Apply(event); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(event); err != nil {
		t.Fatalf("duplicate event: %v", err)
	}
	event.To = "recovering"
	event.Readiness = Blocked
	if err := s.Apply(event); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting sequence error = %v", err)
	}
	if got := s.Snapshot(); got.Overall != Blocked || got.Domains[Lifecycle].State != "running" || got.Domains[Lifecycle].ReasonCode != "event_conflict" {
		t.Fatalf("conflict changed accepted state or improved readiness: %#v", got)
	}
}

func TestApplyRejectsStaleBootAndRuntimeGeneration(t *testing.T) {
	s := newTestStore(t)
	current := Event{BootID: "boot-a", Sequence: 1, Domain: Runtime, From: "unknown", To: "ready", ReasonCode: "started", Readiness: Ready, Generation: 2}
	if err := s.Apply(current); err != nil {
		t.Fatal(err)
	}
	staleBoot := current
	staleBoot.BootID = "boot-old"
	staleBoot.Sequence = 2
	if err := s.Apply(staleBoot); !errors.Is(err, ErrStale) {
		t.Fatalf("stale boot error = %v", err)
	}
	staleGeneration := current
	staleGeneration.Sequence = 2
	staleGeneration.From = "ready"
	staleGeneration.To = "failed"
	staleGeneration.Generation = 1
	if err := s.Apply(staleGeneration); !errors.Is(err, ErrStale) {
		t.Fatalf("stale generation error = %v", err)
	}
	staleBrowser := Event{BootID: "boot-a", Sequence: 2, Domain: Browser, From: "unknown", To: "failed", ReasonCode: "late_failure", Readiness: Degraded, Generation: 1}
	if err := s.Apply(staleBrowser); !errors.Is(err, ErrStale) {
		t.Fatalf("stale browser generation error = %v", err)
	}
	if got := s.Snapshot(); got.Domains[Runtime].State != "ready" || got.Domains[Browser].ReasonCode != "stale_event" || got.Overall != AwaitingHardware {
		t.Fatalf("stale event changed state: %#v", got)
	}
}

func TestApplyRejectsInvalidCodesAndFromState(t *testing.T) {
	s := newTestStore(t)
	badCode := Event{BootID: "boot-a", Sequence: 1, Domain: Lifecycle, From: "unknown", To: "running", ReasonCode: "free form", Readiness: Ready}
	if err := s.Apply(badCode); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid code error = %v", err)
	}
	wrongFrom := badCode
	wrongFrom.ReasonCode = "started"
	wrongFrom.From = "initializing"
	if err := s.Apply(wrongFrom); !errors.Is(err, ErrConflict) {
		t.Fatalf("wrong from-state error = %v", err)
	}
	if got := s.Snapshot().Overall; got != Blocked {
		t.Fatalf("transition conflict readiness = %q, want %q", got, Blocked)
	}
}

func TestOperationIDsMustBeginAtLifecycleAndCannotBeReplayed(t *testing.T) {
	s := newTestStore(t)
	start := Event{BootID: "boot-a", Sequence: 1, Domain: Lifecycle, From: "unknown", To: "running", ReasonCode: "started", Readiness: Ready}
	if err := s.Apply(start); err != nil {
		t.Fatal(err)
	}
	update := Event{BootID: "boot-a", Sequence: 2, Domain: Lifecycle, From: "running", To: "updating", ReasonCode: "update_started", Readiness: Degraded, OperationID: "op-a", OperationState: "running"}
	if err := s.Apply(update); err != nil {
		t.Fatal(err)
	}
	if got := s.Snapshot().Operation; got == nil || got.ID != "op-a" || got.State != "running" {
		t.Fatalf("operation snapshot = %#v", got)
	}
	late := Event{BootID: "boot-a", Sequence: 3, Domain: Config, From: "unknown", To: "verifying", ReasonCode: "verify", Readiness: Degraded, OperationID: "op-old", OperationState: "verifying"}
	if err := s.Apply(late); !errors.Is(err, ErrStale) {
		t.Fatalf("late operation event error = %v", err)
	}
	update.To = "running"
	update.From = "updating"
	update.Sequence = 3
	update.OperationState = "rolled_back"
	if err := s.Apply(update); err != nil {
		t.Fatal(err)
	}
	if got := s.Snapshot().Operation; got != nil {
		t.Fatalf("terminal operation remained active: %#v", got)
	}
}
