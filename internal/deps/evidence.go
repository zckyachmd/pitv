package deps

import (
	"bufio"
	"io"
	"strings"
)

const (
	ExecutableELF     = "elf"
	ExecutableWrapper = "wrapper"
	ExecutableUnknown = "unknown"
)

// ParseDpkgOwners returns a package owner only when one package owns the exact
// executable path. Multiple, missing, or malformed owners remain unknown.
func ParseDpkgOwners(output string, paths ...string) string {
	wanted := make(map[string]bool, len(paths))
	for _, path := range paths {
		if path != "" {
			wanted[path] = true
		}
	}
	owners := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		separator := strings.LastIndex(line, ": ")
		if separator <= 0 || !wanted[line[separator+2:]] {
			continue
		}
		owners[line[:separator]] = true
	}
	if scanner.Err() != nil || len(owners) != 1 {
		return ""
	}
	for owner := range owners {
		return owner
	}
	return ""
}

func DetectExecutableKind(reader io.Reader) string {
	var header [4]byte
	n, err := io.ReadFull(reader, header[:])
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return ExecutableUnknown
	}
	if n >= 4 && string(header[:]) == "\x7fELF" {
		return ExecutableELF
	}
	if n >= 2 && header[0] == '#' && header[1] == '!' {
		return ExecutableWrapper
	}
	return ExecutableUnknown
}
