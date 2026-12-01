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

func TestOperationalTransitionFixtures(t *testing.T) {
	t.Run("disconnected display remains awaiting hardware", func(t *testing.T) {
		s, err := NewStore("boot-a", []Domain{Display})
		if err != nil {
			t.Fatal(err)
		}
		applyStateEvents(t, s, Event{BootID: "boot-a", Sequence: 1, Domain: Display, From: "unknown", To: "disconnected", ReasonCode: "probe_disconnected", Readiness: AwaitingHardware})
		got := s.Snapshot()
		if got.Overall != AwaitingHardware || got.Domains[Display].State != "disconnected" || got.Domains[Audio].State != "unknown" {
			t.Fatalf("display fixture = %#v", got)
		}
	})

	t.Run("unavailable audio degrades without claiming output", func(t *testing.T) {
		s, err := NewStore("boot-a", []Domain{Audio})
		if err != nil {
			t.Fatal(err)
		}
		applyStateEvents(t, s, Event{BootID: "boot-a", Sequence: 1, Domain: Audio, From: "unknown", To: "unavailable", ReasonCode: "output_unavailable", Readiness: Degraded})
		got := s.Snapshot()
		if got.Overall != Degraded || got.Domains[Audio].State != "unavailable" {
			t.Fatalf("audio fixture = %#v", got)
		}
	})

	t.Run("invalid clock and certificate block readiness", func(t *testing.T) {
		s, err := NewStore("boot-a", []Domain{Security})
		if err != nil {
			t.Fatal(err)
		}
		applyStateEvents(t, s,
			Event{BootID: "boot-a", Sequence: 1, Domain: Security, From: "unknown", To: "clock_invalid", ReasonCode: "clock_invalid", Readiness: Blocked},
			Event{BootID: "boot-a", Sequence: 2, Domain: Security, From: "clock_invalid", To: "invalid", ReasonCode: "certificate_invalid", Readiness: Blocked},
		)
		got := s.Snapshot()
		if got.Overall != Blocked || got.Domains[Security].State != "invalid" {
			t.Fatalf("security fixture = %#v", got)
		}
	})

	t.Run("failed provider returns runtime target to Home", func(t *testing.T) {
		s, err := NewStore("boot-a", []Domain{Runtime, RuntimeTarget, Browser})
		if err != nil {
			t.Fatal(err)
		}
		applyStateEvents(t, s,
			Event{BootID: "boot-a", Sequence: 1, Domain: Runtime, From: "unknown", To: "ready", ReasonCode: "home_ready", Readiness: Ready, Generation: 1},
			Event{BootID: "boot-a", Sequence: 2, Domain: RuntimeTarget, From: "unknown", To: "home", ReasonCode: "home_active", Readiness: Ready, Generation: 1},
			Event{BootID: "boot-a", Sequence: 3, Domain: RuntimeTarget, From: "home", To: "web_provider", ReasonCode: "provider_requested", Readiness: Ready, Generation: 2},
			Event{BootID: "boot-a", Sequence: 4, Domain: Browser, From: "unknown", To: "ready", ReasonCode: "provider_ready", Readiness: Ready, Generation: 2},
			Event{BootID: "boot-a", Sequence: 5, Domain: Browser, From: "ready", To: "hung", ReasonCode: "heartbeat_timeout", Readiness: Degraded, Generation: 2},
			Event{BootID: "boot-a", Sequence: 6, Domain: Browser, From: "hung", To: "recovering", ReasonCode: "recovery_started", Readiness: Degraded, Generation: 2},
			Event{BootID: "boot-a", Sequence: 7, Domain: Browser, From: "recovering", To: "failed", ReasonCode: "recovery_exhausted", Readiness: Degraded, Generation: 2},
			Event{BootID: "boot-a", Sequence: 8, Domain: Runtime, From: "ready", To: "recovering", ReasonCode: "provider_failed", Readiness: Degraded, Generation: 2},
			Event{BootID: "boot-a", Sequence: 9, Domain: RuntimeTarget, From: "web_provider", To: "home", ReasonCode: "home_restored", Readiness: Ready, Generation: 3},
			Event{BootID: "boot-a", Sequence: 10, Domain: Runtime, From: "recovering", To: "ready", ReasonCode: "home_ready", Readiness: Ready, Generation: 3},
		)
		got := s.Snapshot()
		if got.Overall != Degraded || got.Domains[RuntimeTarget].State != "home" || got.Domains[Runtime].State != "ready" || got.Domains[Browser].State != "failed" {
			t.Fatalf("provider recovery fixture = %#v", got)
		}
	})

	t.Run("new boot keeps unobserved capabilities unknown", func(t *testing.T) {
		previous, err := NewStore("boot-a", []Domain{Display})
		if err != nil {
			t.Fatal(err)
		}
		applyStateEvents(t, previous, Event{BootID: "boot-a", Sequence: 1, Domain: Display, From: "unknown", To: "usable", ReasonCode: "display_verified", Readiness: Ready})
		rebooted, err := NewStore("boot-b", []Domain{Display})
		if err != nil {
			t.Fatal(err)
		}
		got := rebooted.Snapshot()
		if got.Overall != AwaitingHardware || got.Domains[Display].State != "unknown" {
			t.Fatalf("new boot inferred prior hardware state: %#v", got)
		}
	})
}

func applyStateEvents(t *testing.T, s *Store, events ...Event) {
	t.Helper()
	for _, event := range events {
		if err := s.Apply(event); err != nil {
			t.Fatalf("apply sequence %d domain %s: %v", event.Sequence, event.Domain, err)
		}
	}
}
