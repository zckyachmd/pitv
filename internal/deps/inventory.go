package deps

import (
	"bufio"
	"errors"
	"strings"
)

func ParseDpkgRecord(output string) (Package, error) {
	fields := strings.Split(strings.Trim(output, "\r\n"), "\t")
	if len(fields) != 3 || fields[2] == "" {
		return Package{}, errors.New("invalid dpkg-query record")
	}
	if fields[2] == "not-installed" {
		return Package{StatusKnown: true}, nil
	}
	if fields[0] == "" || fields[1] == "" {
		return Package{}, errors.New("invalid dpkg-query record")
	}
	if fields[2] != "installed" {
		return Package{StatusKnown: false}, nil
	}
	return Package{
		Installed: true, StatusKnown: true, Version: fields[0], Architecture: fields[1],
	}, nil
}

func ParseOSRelease(output string) map[string]string {
	values := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		key, value, ok := strings.Cut(line, "=")
		if !ok || key == "" {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		switch key {
		case "ID", "VERSION_ID", "VERSION_CODENAME":
			values[key] = value
		}
	}
	return values
}
