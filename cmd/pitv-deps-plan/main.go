package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"pitv/inputproof/internal/deps"
)

type observation struct {
	Name               string           `json:"name"`
	Installed          *bool            `json:"installed"`
	Version            string           `json:"version,omitempty"`
	Architecture       string           `json:"architecture,omitempty"`
	Executable         string           `json:"executable,omitempty"`
	ExecutableKind     string           `json:"executable_kind,omitempty"`
	ExecutableOwner    string           `json:"executable_owner,omitempty"`
	OriginKnown        bool             `json:"origin_known"`
	CapabilitiesKnown  bool             `json:"capabilities_known"`
	VersionPolicyKnown bool             `json:"version_policy_known"`
	Disposition        deps.Disposition `json:"disposition"`
	Reason             string           `json:"reason"`
}

type report struct {
	SchemaVersion int               `json:"schema_version"`
	OS            map[string]string `json:"os"`
	Architecture  string            `json:"architecture"`
	Packages      []observation     `json:"packages"`
}

func main() {
	if len(os.Args) != 1 {
		fatal(errors.New("this read-only command accepts no arguments"))
	}
	if _, err := exec.LookPath("dpkg-query"); err != nil {
		fatal(fmt.Errorf("dpkg-query unavailable: %w", err))
	}
	if _, err := exec.LookPath("dpkg"); err != nil {
		fatal(fmt.Errorf("dpkg unavailable: %w", err))
	}
	osRelease, err := os.ReadFile("/etc/os-release")
	if err != nil {
		fatal(fmt.Errorf("read os-release: %w", err))
	}

	requirements := deps.DevelopmentRequirements()
	installed := make(map[string]deps.Package, len(requirements))
	paths := make(map[string]string, len(requirements))
	for _, requirement := range requirements {
		pkg, path, err := queryPackage(requirement.Name, requirement.Executable)
		if err != nil {
			fatal(err)
		}
		installed[requirement.Name] = pkg
		paths[requirement.Name] = path
	}

	results, err := deps.Plan(requirements, installed, compareDpkgVersions)
	if err != nil {
		fatal(err)
	}
	output := report{SchemaVersion: 1, OS: deps.ParseOSRelease(string(osRelease)), Architecture: runtime.GOARCH}
	for i, requirement := range requirements {
		pkg := installed[requirement.Name]
		var present *bool
		if pkg.StatusKnown {
			value := pkg.Installed
			present = &value
		}
		output.Packages = append(output.Packages, observation{
			Name: requirement.Name, Installed: present, Version: pkg.Version,
			Architecture: pkg.Architecture, Executable: paths[requirement.Name],
			ExecutableKind: pkg.ExecutableKind, ExecutableOwner: pkg.ExecutableOwner,
			OriginKnown: pkg.OriginKnown, CapabilitiesKnown: pkg.CapabilitiesKnown,
			VersionPolicyKnown: requirement.VersionPolicyKnown,
			Disposition:        results[i].Disposition, Reason: results[i].Reason,
		})
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		fatal(err)
	}
}

func queryPackage(name, executable string) (deps.Package, string, error) {
	format := "${Version}\\t${Architecture}\\t${db:Status-Status}"
	output, err := exec.Command("dpkg-query", "-W", "-f="+format, name).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return deps.Package{StatusKnown: true}, "", nil
		}
		return deps.Package{}, "", fmt.Errorf("query package %s: %w", name, err)
	}
	pkg, err := deps.ParseDpkgRecord(string(output))
	if err != nil || !pkg.StatusKnown {
		return pkg, "", err
	}
	path, err := exec.LookPath(executable)
	if err != nil {
		return pkg, "", nil
	}
	if resolved, resolveErr := filepath.EvalSymlinks(path); resolveErr == nil {
		path = resolved
	}
	file, err := os.Open(path)
	if err != nil {
		return pkg, path, nil
	}
	kind := deps.DetectExecutableKind(file)
	if err := file.Close(); err != nil {
		return pkg, path, nil
	}
	pkg.ExecutableKind = kind
	owners, err := exec.Command("dpkg-query", "-S", path).Output()
	if err == nil {
		pkg.ExecutableOwner = deps.ParseDpkgOwners(string(owners), path)
	}
	return pkg, path, nil
}

func compareDpkgVersions(installed, operator, required string) (bool, error) {
	command := exec.Command("dpkg", "--compare-versions", installed, operator, required)
	if err := command.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
