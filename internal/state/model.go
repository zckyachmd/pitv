package state

import (
	"errors"
	"regexp"
	"sort"
	"sync"
)

type Domain string
type Code string
type Readiness string

const (
	Lifecycle     Domain = "lifecycle"
	Browser       Domain = "browser"
	Display       Domain = "display"
	Audio         Domain = "audio"
	Remote        Domain = "remote"
	Security      Domain = "security"
	Config        Domain = "configuration"
	Resources     Domain = "resources"
	Runtime       Domain = "runtime"
	RuntimeTarget Domain = "runtime_target"
)

const (
	Ready            Readiness = "ready"
	Degraded         Readiness = "degraded"
	Blocked          Readiness = "blocked"
	AwaitingHardware Readiness = "awaiting_hardware"
)

var (
	ErrStale             = errors.New("stale state event")
	ErrConflict          = errors.New("conflicting state event")
	ErrInvalid           = errors.New("invalid state event")
	codePattern          = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$`)
	idPattern            = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	validDomains         = map[Domain]bool{Lifecycle: true, Browser: true, Display: true, Audio: true, Remote: true, Security: true, Config: true, Resources: true, Runtime: true, RuntimeTarget: true}
	validReadiness       = map[Readiness]bool{Ready: true, Degraded: true, Blocked: true, AwaitingHardware: true}
	validOperationStates = map[Code]bool{"running": true, "verifying": true, "rolling_back": true, "failed": true, "rolled_back": true, "completed": true, "blocked": true}
	validStates          = map[Domain]map[Code]bool{
		Lifecycle:     {"uninstalled": true, "installing": true, "initializing": true, "running": true, "updating": true, "uninstalling": true, "recovering": true},
		Browser:       {"stopped": true, "starting": true, "ready": true, "hung": true, "recovering": true, "failed": true},
		Display:       {"disconnected": true, "connected": true, "usable": true, "unsupported": true},
		Audio:         {"unavailable": true, "ready": true, "muted": true, "recovering": true},
		Remote:        {"unpaired": true, "paired_disconnected": true, "authenticated": true, "active_controller": true},
		Security:      {"clock_invalid": true, "trust_pending": true, "valid": true, "expiring": true, "invalid": true},
		Config:        {"applied": true, "pending": true, "verifying": true, "rolling_back": true, "failed": true, "conflict": true},
		Resources:     {"normal": true, "pressured": true, "critical": true},
		Runtime:       {"stopped": true, "starting": true, "ready": true, "recovering": true, "failed": true},
		RuntimeTarget: {"home": true, "native_media": true, "web_provider": true},
	}
)

type DomainState struct {
	State      Code `json:"state"`
	ReasonCode Code `json:"reason_code,omitempty"`
	readiness  Readiness
}

type Operation struct {
	ID         string `json:"id"`
	State      Code   `json:"state"`
	Generation uint64 `json:"generation"`
}

type Snapshot struct {
	SchemaVersion int                    `json:"schema_version"`
	Overall       Readiness              `json:"overall"`
	Domains       map[Domain]DomainState `json:"domains"`
	Operation     *Operation             `json:"operation"`
}

type Event struct {
	BootID         string    `json:"boot_id"`
	Sequence       uint64    `json:"sequence"`
	Domain         Domain    `json:"domain"`
	From           Code      `json:"from"`
	To             Code      `json:"to"`
	ReasonCode     Code      `json:"reason_code"`
	Readiness      Readiness `json:"readiness"`
	Generation     uint64    `json:"generation,omitempty"`
	OperationID    string    `json:"operation_id,omitempty"`
	OperationState Code      `json:"operation_state,omitempty"`
}

type Store struct {
	mu         sync.RWMutex
	bootID     string
	sequence   uint64
	generation uint64
	last       *Event
	conflict   bool
	required   map[Domain]bool
	domains    map[Domain]DomainState
	operation  *Operation
}

func NewStore(bootID string, required []Domain) (*Store, error) {
	if !idPattern.MatchString(bootID) || len(required) == 0 {
		return nil, ErrInvalid
	}
	s := &Store{bootID: bootID, required: make(map[Domain]bool), domains: make(map[Domain]DomainState, len(validDomains))}
	for _, domain := range required {
		if !validDomains[domain] {
			return nil, ErrInvalid
		}
		s.required[domain] = true
	}
	for domain := range validDomains {
		s.domains[domain] = DomainState{State: "unknown", ReasonCode: "unobserved", readiness: AwaitingHardware}
	}
	return s, nil
}

func (s *Store) Apply(event Event) error {
	if !validEvent(event) {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if event.BootID != s.bootID {
		s.recordReason(event.Domain, "stale_boot_event")
		return ErrStale
	}
	if event.Sequence < s.sequence {
		s.recordReason(event.Domain, "stale_event")
		return ErrStale
	}
	if event.Sequence == s.sequence {
		if s.last != nil && *s.last == event {
			return nil
		}
		s.conflict = true
		s.recordReason(event.Domain, "event_conflict")
		return ErrConflict
	}
	if event.OperationID != "" && s.operation != nil && event.OperationID != s.operation.ID && !startsOperation(event) {
		s.recordReason(event.Domain, "stale_operation")
		return ErrStale
	}
	if event.OperationID != "" && s.operation == nil && !startsOperation(event) {
		s.recordReason(event.Domain, "stale_operation")
		return ErrStale
	}
	if isGenerationScoped(event.Domain) && event.Generation < s.generation {
		s.recordReason(event.Domain, "stale_event")
		return ErrStale
	}
	current := s.domains[event.Domain]
	if current.State != event.From {
		s.conflict = true
		s.recordReason(event.Domain, "event_conflict")
		return ErrConflict
	}
	if isGenerationScoped(event.Domain) && event.Generation > s.generation {
		s.generation = event.Generation
	}
	if event.OperationID != "" {
		if event.Domain == Lifecycle && event.To == "running" && (event.OperationState == "completed" || event.OperationState == "rolled_back") {
			s.operation = nil
		} else {
			s.operation = &Operation{ID: event.OperationID, State: event.OperationState, Generation: event.Generation}
		}
	} else if event.Domain == Lifecycle && event.To == "running" {
		s.operation = nil
	}
	s.domains[event.Domain] = DomainState{State: event.To, ReasonCode: event.ReasonCode, readiness: event.Readiness}
	s.sequence = event.Sequence
	accepted := event
	s.last = &accepted
	return nil
}

func (s *Store) recordReason(domain Domain, reason Code) {
	status := s.domains[domain]
	status.ReasonCode = reason
	s.domains[domain] = status
}

func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	domains := make(map[Domain]DomainState, len(s.domains))
	for domain, status := range s.domains {
		domains[domain] = status
	}
	var operation *Operation
	if s.operation != nil {
		copy := *s.operation
		operation = &copy
	}
	return Snapshot{SchemaVersion: 1, Overall: s.overallLocked(), Domains: domains, Operation: operation}
}

func (s *Store) overallLocked() Readiness {
	if s.conflict {
		return Blocked
	}
	readiness := Ready
	for domain := range s.required {
		observed := s.domains[domain].readiness
		if rank(observed) > rank(readiness) {
			readiness = observed
		}
	}
	return readiness
}

func validEvent(event Event) bool {
	return idPattern.MatchString(event.BootID) && (event.OperationID == "" || idPattern.MatchString(event.OperationID)) &&
		event.Sequence > 0 && validDomains[event.Domain] &&
		validState(event.Domain, event.From) && validState(event.Domain, event.To) &&
		codePattern.MatchString(string(event.ReasonCode)) && validReadiness[event.Readiness] &&
		((event.OperationID == "" && event.OperationState == "") ||
			(event.OperationID != "" && validOperationStates[event.OperationState]))
}

func isRuntimeDomain(domain Domain) bool { return domain == Runtime || domain == RuntimeTarget }

func isGenerationScoped(domain Domain) bool {
	return isRuntimeDomain(domain) || domain == Browser
}

func startsOperation(event Event) bool {
	return event.Domain == Lifecycle && event.OperationState == "running" &&
		(event.To == "installing" || event.To == "updating" || event.To == "uninstalling")
}

func validState(domain Domain, code Code) bool {
	return code == "unknown" || validStates[domain][code]
}

func rank(readiness Readiness) int {
	switch readiness {
	case Ready:
		return 0
	case Degraded:
		return 1
	case AwaitingHardware:
		return 2
	case Blocked:
		return 3
	default:
		return 3
	}
}

func Domains() []Domain {
	domains := make([]Domain, 0, len(validDomains))
	for domain := range validDomains {
		domains = append(domains, domain)
	}
	sort.Slice(domains, func(i, j int) bool { return domains[i] < domains[j] })
	return domains
}
