package compiler

import (
	"fmt"
	"path/filepath"
	"regexp"
)

// ascCrash matches the report of an asc crash and the last line of an uncaught Node error.
const ascCrash = `(?m)^▌ Whoops|^Node\.js v`

// NewAssemblyScript compiles AssemblyScript with asc on Node. wasi-shim replaces the globals that would need a
// JavaScript host. The Node options keep four concurrent builds inside the compile time limit (application.md §4.3).
func NewAssemblyScript(config Config) (*Compiler, error) {
	packages := filepath.Join(config.ToolchainDir, "node_modules")
	crash := regexp.MustCompile(ascCrash)
	return newCompiler(config, strategy{
		sourceFile:  "main.ts",
		environment: []string{"OPENSSL_CONF=/dev/null"},
		crashed:     func(status stepStatus) bool { return crash.Match(status.output) },
		steps: func(workspace string) ([][]string, error) {
			// asc resolves --lib and --runtime against its working directory, absolute paths included.
			shim, err := filepath.Rel(workspace, filepath.Join(packages, "@assemblyscript", "wasi-shim", "assembly"))
			if err != nil {
				return nil, fmt.Errorf("locate wasi-shim: %w", err)
			}
			// Without --enable-source-maps, asc.js starts a second Node process.
			argv := []string{filepath.Join(config.ToolchainDir, "node"), "--liftoff-only", "--v8-pool-size=1", "--enable-source-maps",
				filepath.Join(packages, "assemblyscript", "bin", "asc.js"), "main.ts", "--lib", shim, "--use", "ASC_WASI=1"}
			for _, global := range []string{"abort", "trace", "seed", "console", "crypto", "performance", "process", "Date"} {
				argv = append(argv, "--use", global+"=wasi_"+global)
			}
			if config.Profiling {
				runtime, err := filepath.Rel(workspace, filepath.Join(config.ToolchainDir, "counting-runtime"))
				if err != nil {
					return nil, fmt.Errorf("locate counting runtime: %w", err)
				}
				// --debug keeps the function names; it does not change the optimisation.
				argv = append(argv, filepath.Join(runtime, "counters.ts"), "--runtime", filepath.Join(runtime, "index"), "--debug")
			}
			return [][]string{append(argv, "--exportStart", "_start", "-O2", "-o", moduleFile)}, nil
		},
	})
}
