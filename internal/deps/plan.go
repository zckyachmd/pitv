package deps

import "errors"

type Disposition string

const (
	ReuseCompatible     Disposition = "REUSE_COMPATIBLE"
	InstallMissing      Disposition = "INSTALL_MISSING"
	Incompatible        Disposition = "INCOMPATIBLE"
	Unknown             Disposition = "UNKNOWN"
	OptionalUnavailable Disposition = "OPTIONAL_UNAVAILABLE"
)

type Requirement struct {
	Name               string
	Executable         string
	Optional           bool
	Architecture       string
	VersionPolicyKnown bool
	MinVersion         string
	MaxVersion         string
	AllowedOrigins     []string
	Capabilities       []string
}

type Package struct {
	Installed         bool
	StatusKnown       bool
	Version           string
	Architecture      string
	Origin            string
	OriginKnown       bool
	Capabilities      map[string]bool
	CapabilitiesKnown bool
	ExecutableKind    string
	ExecutableOwner   string
}

type Result struct {
	Name        string      `json:"name"`
	Disposition Disposition `json:"disposition"`
	Reason      string      `json:"reason"`
}

type VersionCompare func(installed, operator, required string) (bool, error)

var ErrInvalidRequirement = errors.New("invalid dependency requirement")

func Plan(requirements []Requirement, installed map[string]Package, compare VersionCompare) ([]Result, error) {
	results := make([]Result, 0, len(requirements))
	for _, requirement := range requirements {
		if requirement.Name == "" || requirement.Architecture == "" || (requirement.VersionPolicyKnown && requirement.MinVersion == "" && requirement.MaxVersion == "") {
			return nil, ErrInvalidRequirement
		}
		pkg, exists := installed[requirement.Name]
		if !exists {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "package was not queried"})
			continue
		}
		if pkg.StatusKnown && !pkg.Installed {
			disposition := InstallMissing
			reason := "required package is not installed"
			if requirement.Optional {
				disposition, reason = OptionalUnavailable, "optional package is not installed"
			}
			results = append(results, Result{Name: requirement.Name, Disposition: disposition, Reason: reason})
			continue
		}
		if !pkg.StatusKnown || !pkg.Installed {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "package status is unknown"})
			continue
		}
		if pkg.Architecture == "" {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "package architecture is unknown"})
			continue
		}
		if pkg.Architecture != requirement.Architecture {
			results = append(results, Result{Name: requirement.Name, Disposition: Incompatible, Reason: "package architecture does not match the supported target"})
			continue
		}
		if pkg.Version == "" || pkg.ExecutableOwner == "" || pkg.ExecutableKind == "" {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "executable owner does not match the package"})
			continue
		}
		if pkg.ExecutableOwner != requirement.Name {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "executable is owned by a different package"})
			continue
		}
		if pkg.ExecutableKind != "elf" {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "executable is a wrapper or unrecognized format"})
			continue
		}
		if !requirement.VersionPolicyKnown {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "supported package version range is not documented"})
			continue
		}
		if !pkg.OriginKnown {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "package origin is unverified"})
			continue
		}
		if len(requirement.AllowedOrigins) == 0 {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "no supported package origin is documented"})
			continue
		}
		if !contains(requirement.AllowedOrigins, pkg.Origin) {
			results = append(results, Result{Name: requirement.Name, Disposition: Incompatible, Reason: "package origin is outside the documented allowlist"})
			continue
		}
		if compare == nil {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "supported version range cannot be checked"})
			continue
		}
		if requirement.MinVersion != "" {
			ok, err := compare(pkg.Version, ">=", requirement.MinVersion)
			if err != nil {
				results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "package version comparison failed"})
				continue
			}
			if !ok {
				results = append(results, Result{Name: requirement.Name, Disposition: Incompatible, Reason: "package version is below the supported range"})
				continue
			}
		}
		if requirement.MaxVersion != "" {
			ok, err := compare(pkg.Version, "<=", requirement.MaxVersion)
			if err != nil {
				results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "package version comparison failed"})
				continue
			}
			if !ok {
				results = append(results, Result{Name: requirement.Name, Disposition: Incompatible, Reason: "package version is above the supported range"})
				continue
			}
		}
		if len(requirement.Capabilities) > 0 && !pkg.CapabilitiesKnown {
			results = append(results, Result{Name: requirement.Name, Disposition: Unknown, Reason: "required runtime capabilities have not been verified"})
			continue
		}
		missingCapability := false
		for _, capability := range requirement.Capabilities {
			if !pkg.Capabilities[capability] {
				missingCapability = true
				break
			}
		}
		if missingCapability {
			results = append(results, Result{Name: requirement.Name, Disposition: Incompatible, Reason: "required runtime capability is unavailable"})
			continue
		}
		results = append(results, Result{Name: requirement.Name, Disposition: ReuseCompatible, Reason: "package, provenance, executable, version, and required capabilities are verified"})
	}
	return results, nil
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
