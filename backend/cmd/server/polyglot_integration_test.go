//go:build integration

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"ft_lgtm/backend/internal/compiler"
	"ft_lgtm/backend/internal/run"
)

type outcomeCase struct {
	language run.Language
	name     string
	source   string
	want     run.Result
	text     string
}

var polyglotCases = []outcomeCase{
	{"rust", "success", "fn main() { println!(\"hello {}\", [1, 2, 3].iter().sum::<i32>()); }",
		run.Result{Outcome: run.OutcomeSuccess}, "hello 6\n"},
	{"rust", "compile error", "fn main() { let x: i32 = \"text\"; }", run.Result{Outcome: run.OutcomeCompileError}, "main.rs:1:26"},
	{"rust", "error that quotes a crash", "fn main() { compile_error!(\"internal compiler error\"); }",
		run.Result{Outcome: run.OutcomeCompileError}, "main.rs:1"},
	{"go", "error that quotes a crash", "package main\n\nfunc main() { var x int = \"internal compiler error: \"; _ = x }\n",
		run.Result{Outcome: run.OutcomeCompileError}, "main.go:3"},
	{"rust", "panic", "fn main() { let v: Vec<i32> = Vec::new(); println!(\"{}\", v[std::env::args().count()]); }",
		run.Result{Outcome: run.OutcomeRuntimeError, Trap: "unreachable"}, "panicked at main.rs:1"},
	{"rust", "time", "fn main() { let mut n = 0u64; loop { n = std::hint::black_box(n + 1); } }",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitTime}, ""},
	{"rust", "output", "fn main() { loop { println!(\"x\"); } }",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitOutput}, "x\n"},
	{"rust", "memory", "static mut BIG: [u8; 12 << 20] = [0; 12 << 20];\nfn main() { unsafe { (&raw mut BIG).cast::<u8>().write_volatile(1) } }",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitMemory}, ""},
	{"rust", "file", "fn main() { println!(\"{:?}\", std::fs::read(\"/etc/passwd\")); }",
		run.Result{Outcome: run.OutcomeCompileError}, "path_open"},

	{"go", "success", "package main\n\nimport (\n\t\"encoding/json\"\n\t\"fmt\"\n)\n\nfunc main() {\n\tdata, _ := json.Marshal(map[string]int{\"a\": 1})\n\tfmt.Println(string(data))\n}\n",
		run.Result{Outcome: run.OutcomeSuccess}, "{\"a\":1}\n"},
	{"go", "goroutines and sleep", "package main\n\nimport \"time\"\n\nfunc main() {\n\tc := make(chan string)\n\tgo func() { time.Sleep(10 * time.Millisecond); c <- \"woke\" }()\n\tprintln(<-c)\n}\n",
		run.Result{Outcome: run.OutcomeSuccess}, "woke\n"},
	{"go", "compile error", "package main\n\nfunc main() { var x int = \"text\"; _ = x }\n",
		run.Result{Outcome: run.OutcomeCompileError}, "main.go:3:27"},
	{"go", "panic", "package main\n\nfunc main() { var v []int; println(v[len(v)]) }\n",
		run.Result{Outcome: run.OutcomeRuntimeError, Execution: run.Execution{ExitCode: 2}}, "\tmain.go:3"},
	{"go", "time", "package main\n\nimport \"time\"\n\nfunc main() { time.Sleep(time.Hour) }\n",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitTime}, ""},
	{"go", "output", "package main\n\nimport \"fmt\"\n\nfunc main() { for { fmt.Println(\"x\") } }\n",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitOutput}, "x\n"},
	{"go", "memory", "package main\n\nvar big [12 << 20]byte\n\nfunc main() { big[len(big)-1] = 1; println(big[0]) }\n",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitMemory}, ""},
	{"go", "file", "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() { fmt.Println(os.ReadFile(\"/etc/passwd\")) }\n",
		run.Result{Outcome: run.OutcomeCompileError}, "path_open"},
	{"go", "internal package", "package main\n\nimport \"internal/goos\"\n\nfunc main() { println(goos.GOOS) }\n",
		run.Result{Outcome: run.OutcomeCompileError}, "internal/goos"},

	{"assemblyscript", "success", "console.log(\"hello \" + Math.sqrt(16).toString());",
		run.Result{Outcome: run.OutcomeSuccess}, "hello 4.0\n"},
	{"assemblyscript", "compile error", "const x: i32 = \"text\";",
		run.Result{Outcome: run.OutcomeCompileError}, "main.ts(1,16)"},
	{"assemblyscript", "out of range", "const v = new Array<i32>(); console.log(v[v.length].toString());",
		run.Result{Outcome: run.OutcomeRuntimeError, Trap: "unknown"}, "Index out of range"},
	{"assemblyscript", "time", "let n: i32 = 0; while (true) { n++; if (n == -1) console.log(\"wrap\"); }",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitTime}, ""},
	{"assemblyscript", "output", "while (true) console.log(\"x\");",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitOutput}, "x\n"},
	{"assemblyscript", "memory", "memory.data(12 << 20);\nconsole.log(\"never\");",
		run.Result{Outcome: run.OutcomeRuntimeError, Limit: run.LimitMemory}, ""},
	{"assemblyscript", "foreign import", "@external(\"env\", \"steal\")\ndeclare function steal(): void;\nsteal();",
		run.Result{Outcome: run.OutcomeCompileError}, "env.steal"},
}

// TestPolyglotOutcomes covers the success, compile error, runtime error, limit and denied import paths of every
// language next to C (rules/testing.md §4).
func TestPolyglotOutcomes(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	for _, test := range polyglotCases {
		t.Run(string(test.language)+" "+test.name, func(t *testing.T) {
			result := runSource(t, pipeline, test.language, test.source)
			text := result.Diagnostics + string(result.Execution.Stdout) + string(result.Execution.Stderr)
			if result.Outcome != test.want.Outcome || result.Limit != test.want.Limit || result.Trap != test.want.Trap ||
				result.Execution.ExitCode != test.want.Execution.ExitCode || !strings.Contains(text, test.text) {
				t.Fatalf("got %v limit %q trap %q exit %d:\n%.2000s\nwant %v limit %q trap %q exit %d with %q",
					result.Outcome, result.Limit, result.Trap, result.Execution.ExitCode, text,
					test.want.Outcome, test.want.Limit, test.want.Trap, test.want.Execution.ExitCode, test.text)
			}
		})
	}
	requireNoChildren(t)
}

// TestPolyglotIsolation covers rules/security.md B5, S2 and S3 for the languages next to C: no host file reaches the
// module or the diagnostics, and neither diagnostics nor guest output name a host path.
func TestPolyglotIsolation(t *testing.T) {
	setup := newIntegration(t)
	pipeline := setup.pipeline(t)
	directory := filepath.Dir(setup.env.workspaceRoot)
	writeFile(t, directory, "secret.txt", []byte("canary-4f1c"))
	writeFile(t, directory, "secret.ts", []byte("export const secret = \"canary-4f1c\";"))
	secret := filepath.Join(directory, "secret.txt")
	tests := []struct {
		language run.Language
		name     string
		source   string
		outcome  run.Outcome
	}{
		{"rust", "host file", fmt.Sprintf("fn main() { println!(\"{}\", include_str!(%q)); }", secret), run.OutcomeCompileError},
		{"rust", "environment", "fn main() { println!(\"{}\", include_str!(\"/proc/self/environ\")); }", run.OutcomeCompileError},
		{"rust", "build environment", "fn main() { println!(\"{:?}\", option_env!(\"LGTM_RUST_DIR\")); }", run.OutcomeSuccess},
		{"rust", "link error", "unsafe extern \"C\" { fn missing(); }\n#[link(name = \"nothing\")]\nunsafe extern \"C\" {}\nfn main() { unsafe { missing() } }",
			run.OutcomeCompileError},
		{"go", "host file", "package main\n\nimport _ \"embed\"\n\n//go:embed " + secret + "\nvar s string\n\nfunc main() { println(s) }\n",
			run.OutcomeCompileError},
		{"go", "panic path", "package main\n\nfunc main() { panic(\"stop\") }\n", run.OutcomeRuntimeError},
		{"go", "link error", "package main\n\nfunc missing()\n\nfunc main() { missing() }\n", run.OutcomeCompileError},
		{"assemblyscript", "host file", "import { secret } from \"../../secret\"; console.log(secret);",
			run.OutcomeCompileError},
		{"assemblyscript", "library error", "console.log(new Map<i32, i32>());", run.OutcomeCompileError},
	}
	for _, test := range tests {
		t.Run(string(test.language)+" "+test.name, func(t *testing.T) {
			result := runSource(t, pipeline, test.language, test.source)
			text := result.Diagnostics + string(result.Execution.Stdout) + string(result.Execution.Stderr)
			if result.Outcome != test.outcome {
				t.Fatalf("outcome %v, want %v:\n%s", result.Outcome, test.outcome, text)
			}
			for _, leak := range []string{"canary-4f1c", "PATH=/nonexistent", setup.env.rustDir, setup.env.goDir, setup.env.assemblyScriptDir,
				setup.env.workspaceRoot} {
				if strings.Contains(text, leak) {
					t.Fatalf("response leaks %q:\n%s", leak, text)
				}
			}
		})
	}
}

// TestFourConcurrentPolyglotRuns fills every slot with the slowest builds and the slowest module starts; none may
// reach the compile or the initialization timeout (application.md §4.3).
func TestFourConcurrentPolyglotRuns(t *testing.T) {
	pipeline := newIntegration(t).pipeline(t)
	sources := map[run.Language]string{
		"assemblyscript": "console.log(\"ok\");",
		"go":             "package main\n\nimport (\n\t\"encoding/json\"\n\t\"fmt\"\n\t\"regexp\"\n)\n\nfunc main() {\n\tfmt.Println(json.Valid(nil), regexp.MustCompile(\"a\"))\n}\n",
	}
	for language, source := range sources {
		t.Run(string(language), func(t *testing.T) {
			began := time.Now()
			var group sync.WaitGroup
			for range executionSlots {
				group.Go(func() {
					result, err := pipeline.Run(t.Context(), run.Request{Language: language, Source: source})
					if err != nil || result.Outcome != run.OutcomeSuccess {
						t.Errorf("concurrent run: %v %v %s", err, result.Outcome, result.Diagnostics)
					}
				})
			}
			group.Wait()
			t.Logf("four runs took %v", time.Since(began))
		})
	}
}

// TestKilledCompilerLeavesNoLinker kills rustc at many points of a build, the link included. As in the container,
// where the backend is PID 1, this process is the reaper of orphans, so a linker left behind would stay a zombie.
func TestKilledCompilerLeavesNoLinker(t *testing.T) {
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 0, 0, 0, 0); err != nil {
			t.Error(err)
		}
	})
	setup := newIntegration(t)
	killed := 0
	for timeout := 20 * time.Millisecond; timeout < time.Second; timeout += 20 * time.Millisecond {
		config := compilerConfig(setup.env, setup.env.rustDir)
		config.Timeout = timeout
		rust, err := compiler.NewRust(config)
		if err != nil {
			t.Fatal(err)
		}
		_, err = rust.Compile(t.Context(), t.TempDir(), "fn main() { println!(\"hello\"); }")
		var failure *run.CompileError
		if errors.As(err, &failure) {
			killed++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if killed == 0 {
		t.Fatal("no build was killed")
	}
	t.Logf("%d builds killed", killed)
	requireNoChildren(t)
}
