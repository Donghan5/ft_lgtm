package compiler

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var errLinkCommand = errors.New("invalid link command")

// parseLinkCommand reads the output of `clang -### <driver link arguments>` and returns the wasm-ld argv it would
// run. The link step runs that argv directly so a killed link leaves no zombie (application.md §4). Clang prints the
// command as its last line, each argument in double quotes with `"`, `\` and `$` escaped by a backslash.
func parseLinkCommand(driverOutput string, linker string) ([]string, error) {
	lines := strings.Split(strings.TrimRight(driverOutput, "\n"), "\n")
	argv, err := splitQuoted(strings.TrimSpace(lines[len(lines)-1]))
	if err != nil {
		return nil, err
	}
	if len(argv) == 0 || argv[0] != linker {
		return nil, fmt.Errorf("%w: does not start with %s", errLinkCommand, linker)
	}
	if !slices.Contains(argv, objectFile) || !containsPair(argv, "-o", moduleFile) {
		return nil, fmt.Errorf("%w: does not link %s into %s", errLinkCommand, objectFile, moduleFile)
	}
	return argv, nil
}

func splitQuoted(line string) ([]string, error) {
	var argv []string
	for line != "" {
		if line[0] != '"' {
			return nil, fmt.Errorf("%w: unquoted argument", errLinkCommand)
		}
		argument, rest, err := readQuoted(line[1:])
		if err != nil {
			return nil, err
		}
		argv = append(argv, argument)
		line = strings.TrimLeft(rest, " ")
	}
	return argv, nil
}

func readQuoted(text string) (string, string, error) {
	var argument strings.Builder
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '"':
			return argument.String(), text[index+1:], nil
		case '\\':
			index++
			if index == len(text) {
				return "", "", fmt.Errorf("%w: dangling escape", errLinkCommand)
			}
		}
		argument.WriteByte(text[index])
	}
	return "", "", fmt.Errorf("%w: unterminated quote", errLinkCommand)
}

func containsPair(argv []string, first, second string) bool {
	for index := range len(argv) - 1 {
		if argv[index] == first && argv[index+1] == second {
			return true
		}
	}
	return false
}
