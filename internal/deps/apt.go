package deps

import (
	"bufio"
	"errors"
	"fmt"
	"strings"
)

type AptAction struct {
	Package     string
	Kind        string
	FromVersion string
	ToVersion   string
}

var ErrUnsafeAptPlan = errors.New("apt simulation contains an unapproved package change")

func ParseAptSimulation(output string) ([]AptAction, error) {
	var actions []AptAction
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "Inst":
			if len(fields) < 2 {
				return nil, errors.New("malformed apt install action")
			}
			action := AptAction{Package: fields[1], Kind: "install"}
			for _, field := range fields[2:] {
				if strings.HasPrefix(field, "[") && strings.HasSuffix(field, "]") {
					action.FromVersion = strings.Trim(field, "[]")
				}
				if strings.HasPrefix(field, "(") {
					action.ToVersion = strings.TrimPrefix(field, "(")
				}
			}
			if action.ToVersion == "" {
				return nil, errors.New("apt install action has no target version")
			}
			actions = append(actions, action)
		case "Remv":
			if len(fields) < 2 {
				return nil, errors.New("malformed apt removal action")
			}
			actions = append(actions, AptAction{Package: fields[1], Kind: "remove"})
		case "Conf":
			// Configuration of a package is not a package-set change.
		default:
			continue
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return actions, nil
}

// ValidateAptActions accepts only new installs explicitly present in the
// reviewed allowlist. Upgrades, downgrades, removals, and transitive changes
// outside that complete list are blocked before any package command runs.
func ValidateAptActions(actions []AptAction, allowedInstalls []string) error {
	allowed := make(map[string]bool, len(allowedInstalls))
	for _, name := range allowedInstalls {
		if name == "" {
			return errors.New("empty package in apt allowlist")
		}
		allowed[name] = true
	}
	for _, action := range actions {
		if action.Kind != "install" || !allowed[action.Package] || action.FromVersion != "" || action.ToVersion == "" {
			return fmt.Errorf("%w: %s %s", ErrUnsafeAptPlan, action.Kind, action.Package)
		}
	}
	return nil
}
