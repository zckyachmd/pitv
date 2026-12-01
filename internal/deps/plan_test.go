package deps

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestPlanRequiresVerifiedPackageAndRuntimeEvidence(t *testing.T) {
	req := Requirement{
		Name: "chromium", Architecture: "arm64", VersionPolicyKnown: true, MinVersion: "1:150.0",
		AllowedOrigins: []string{"Debian Trixie"}, Capabilities: []string{"sandbox", "gpu"},
	}
	compare := func(installed, operator, required string) (bool, error) {
		if installed != "1:156.0" || operator != ">=" || required != "1:150.0" {
			t.Fatalf("unexpected version comparison %q %q %q", installed, operator, required)
		}
		return true, nil
	}
	base := Package{
		Installed: true, StatusKnown: true, Version: "1:156.0", Architecture: "arm64",
		Origin: "Debian Trixie", OriginKnown: true, ExecutableOwner: "chromium", ExecutableKind: ExecutableELF,
		Capabilities: map[string]bool{"sandbox": true, "gpu": true}, CapabilitiesKnown: true,
	}

	tests := []struct {
		name string
		pkg  Package
		want Disposition
	}{
		{name: "verified compatible", pkg: base, want: ReuseCompatible},
		{name: "unknown architecture", pkg: withArchitecture(base, ""), want: Unknown},
		{name: "wrong architecture", pkg: withArchitecture(base, "armhf"), want: Incompatible},
		{name: "unsupported capability", pkg: withCapabilities(base, map[string]bool{"sandbox": true, "gpu": false}), want: Incompatible},
		{name: "unverified capabilities", pkg: withCapabilityState(base, false), want: Unknown},
		{name: "wrapper executable", pkg: withExecutableKind(base, ExecutableWrapper), want: Unknown},
		{name: "unverified provenance", pkg: withOriginState(base, false), want: Unknown},
		{name: "wrong origin", pkg: withOrigin(base, "third-party"), want: Incompatible},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Plan([]Requirement{req}, map[string]Package{"chromium": tt.pkg}, compare)
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Disposition != tt.want {
				t.Fatalf("got %s, want %s (%s)", got[0].Disposition, tt.want, got[0].Reason)
			}
		})
	}
}

func TestPlanDistinguishesMissingOptionalRequiredAndUnknown(t *testing.T) {
	requirements := []Requirement{
		{Name: "required", Architecture: "arm64"},
		{Name: "optional", Architecture: "arm64", Optional: true},
		{Name: "unqueried", Architecture: "arm64"},
	}
	observed := map[string]Package{
		"required": {StatusKnown: true},
		"optional": {StatusKnown: true},
	}
	got, err := Plan(requirements, observed, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Disposition{InstallMissing, OptionalUnavailable, Unknown}
	for i := range want {
		if got[i].Disposition != want[i] {
			t.Fatalf("%s: got %s, want %s", got[i].Name, got[i].Disposition, want[i])
		}
	}
}

func TestPlanVersionBoundsUseInjectedDpkgComparator(t *testing.T) {
	req := Requirement{Name: "runtime", Architecture: "arm64", VersionPolicyKnown: true, MinVersion: "2", MaxVersion: "4", AllowedOrigins: []string{"Debian Trixie"}}
	pkg := Package{Installed: true, StatusKnown: true, Version: "3", Architecture: "arm64", Origin: "Debian Trixie", OriginKnown: true, ExecutableOwner: "runtime", ExecutableKind: ExecutableELF}
	var calls []string
	compare := func(installed, operator, required string) (bool, error) {
		calls = append(calls, operator+required)
		return installed == "3", nil
	}
	got, err := Plan([]Requirement{req}, map[string]Package{"runtime": pkg}, compare)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Disposition != ReuseCompatible || !reflect.DeepEqual(calls, []string{">=2", "<=4"}) {
		t.Fatalf("result=%+v comparisons=%v", got[0], calls)
	}
	got, err = Plan([]Requirement{req}, map[string]Package{"runtime": pkg}, nil)
	if err != nil || got[0].Disposition != Unknown {
		t.Fatalf("missing comparator must remain unknown: result=%+v err=%v", got[0], err)
	}
}

func TestParseDpkgOwnersRequiresExactUniquePath(t *testing.T) {
	if got := ParseDpkgOwners("chromium: /usr/bin/chromium\n", "/usr/bin/chromium"); got != "chromium" {
		t.Fatalf("got owner %q", got)
	}
	if got := ParseDpkgOwners("chromium: /usr/bin/chromium\nother: /usr/bin/chromium\n", "/usr/bin/chromium"); got != "" {
		t.Fatalf("ambiguous ownership must be unknown, got %q", got)
	}
	if got := ParseDpkgOwners("chromium: /usr/bin/chromium\n", "/usr/bin/chromium-wrapper"); got != "" {
		t.Fatalf("non-matching path must be unknown, got %q", got)
	}
}

func TestDetectExecutableKindDistinguishesELFWrapperAndUnknown(t *testing.T) {
	for _, tt := range []struct {
		name string
		data []byte
		want string
	}{
		{name: "ELF", data: []byte{0x7f, 'E', 'L', 'F'}, want: ExecutableELF},
		{name: "wrapper", data: []byte("#!/bin/sh\nexec chromium-bin\n"), want: ExecutableWrapper},
		{name: "unknown", data: []byte("not an executable"), want: ExecutableUnknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := DetectExecutableKind(bytes.NewReader(tt.data)); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseAndValidateAptSimulation(t *testing.T) {
	output := strings.Join([]string{
		"Inst chromium (1:156.0.1 Debian:13/trixie)",
		"Inst libexample (1.2 Debian:13/trixie)",
		"Conf chromium (1:156.0.1 Debian:13/trixie)",
	}, "\n")
	actions, err := ParseAptSimulation(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAptActions(actions, []string{"chromium", "libexample"}); err != nil {
		t.Fatalf("reviewed install set rejected: %v", err)
	}

	for _, fixture := range []string{
		"Inst chromium [1:155.0] (1:156.0 Debian:13/trixie)",
		"Remv avahi-daemon [0.8-1]",
		"Inst unrelated (1.0 Debian:13/trixie)",
	} {
		t.Run(fixture, func(t *testing.T) {
			changes, err := ParseAptSimulation(fixture)
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateAptActions(changes, []string{"chromium"}); !errors.Is(err, ErrUnsafeAptPlan) {
				t.Fatalf("unsafe simulation must be blocked, got %v", err)
			}
		})
	}
}

func TestPlanDoesNotMutateInventory(t *testing.T) {
	req := []Requirement{{Name: "optional", Architecture: "arm64", Optional: true}}
	observed := map[string]Package{"optional": {StatusKnown: true}}
	before := map[string]Package{"optional": observed["optional"]}
	if _, err := Plan(req, observed, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(observed, before) {
		t.Fatal("read-only plan mutated package inventory")
	}
}

func withArchitecture(pkg Package, value string) Package { pkg.Architecture = value; return pkg }
func withCapabilities(pkg Package, value map[string]bool) Package {
	pkg.Capabilities = value
	return pkg
}
func withCapabilityState(pkg Package, value bool) Package  { pkg.CapabilitiesKnown = value; return pkg }
func withExecutableKind(pkg Package, value string) Package { pkg.ExecutableKind = value; return pkg }
func withOriginState(pkg Package, value bool) Package      { pkg.OriginKnown = value; return pkg }
func withOrigin(pkg Package, value string) Package         { pkg.Origin = value; return pkg }

func TestPlanRejectsInvalidRequirement(t *testing.T) {
	if _, err := Plan([]Requirement{{Name: "missing-architecture"}}, nil, nil); !errors.Is(err, ErrInvalidRequirement) {
		t.Fatalf("expected invalid requirement, got %v", err)
	}
}

func TestDevelopmentRequirementsRequirePairingQRAndKeepEnginesOptional(t *testing.T) {
	byName := make(map[string]Requirement)
	for _, requirement := range DevelopmentRequirements() {
		byName[requirement.Name] = requirement
	}
	if qr := byName["qrencode"]; qr.Optional || qr.Executable != "qrencode" {
		t.Fatalf("pairing QR must be required: %+v", qr)
	}
	if browser := byName["chromium"]; !browser.Optional {
		t.Fatalf("provider browser must remain optional for core review: %+v", browser)
	}
}

func TestParseDpkgRecord(t *testing.T) {
	installed, err := ParseDpkgRecord("1:156.0\tarm64\tinstalled")
	if err != nil || !installed.Installed || !installed.StatusKnown || installed.Version != "1:156.0" || installed.Architecture != "arm64" {
		t.Fatalf("installed package parse: %+v, %v", installed, err)
	}
	unpacked, err := ParseDpkgRecord("1.0\tarm64\tunpacked")
	if err != nil || unpacked.StatusKnown {
		t.Fatalf("non-installed package must remain unknown: %+v, %v", unpacked, err)
	}
	missing, err := ParseDpkgRecord("\t\tnot-installed")
	if err != nil || !missing.StatusKnown || missing.Installed {
		t.Fatalf("known absent package: %+v, %v", missing, err)
	}
	if _, err := ParseDpkgRecord("\tarm64\tinstalled"); err == nil {
		t.Fatal("malformed package record accepted")
	}
}

func TestParseOSReleaseKeepsOnlySupportedFields(t *testing.T) {
	got := ParseOSRelease("ID=debian\nVERSION_ID=\"13\"\nVERSION_CODENAME=trixie\nNAME=Debian\n")
	want := map[string]string{"ID": "debian", "VERSION_ID": "13", "VERSION_CODENAME": "trixie"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
