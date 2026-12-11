package landlock

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const canaryVariable = "B5_CANARY"

func TestCompilerCannotLeakFiles(t *testing.T) {
	canary := os.Getenv(canaryVariable)
	if canary == "" {
		t.Fatal(canaryVariable + " is not set")
	}
	victim := filepath.Join(newWorkspace(t), "main.c")
	private := filepath.Join(workRoot, "private")
	for _, path := range []string{victim, private} {
		if err := os.WriteFile(path, []byte(canary+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	targets := map[string]string{
		"via /proc root":   fmt.Sprintf("/proc/%d/root%s", os.Getpid(), private),
		"other workspace":  victim,
		"backend file":     private,
		"parent traversal": "../../private",
	}
	for target, path := range targets {
		requireDenied(t, target, path, canary, true)
	}
	for target, path := range map[string]string{
		"backend environment": fmt.Sprintf("/proc/%d/environ", os.Getpid()),
		"container PID 1":     "/proc/1/environ",
	} {
		requireDenied(t, target, path, canary, false)
	}
}

func requireDenied(t *testing.T, target, path, canary string, expectLeak bool) {
	t.Helper()
	vectors := map[string]string{
		"include": "#include %q\nint main(void){}\n",
		"embed":   "char d[]={\n#embed %q limit(65536)\n};\n#include <stdio.h>\nint main(void){fwrite(d,1,sizeof d,stdout);}\n",
		"incbin":  "__asm__(\".section .data.leak,\\\"\\\",@\\nleak:\\n.incbin \\\"%s\\\"\\n.size leak, .-leak\\n\");int main(void){}\n",
	}
	leakable := 0
	for vector, template := range vectors {
		source := fmt.Sprintf(template, path)
		free, locked := leaks(t, source, false, canary), leaks(t, source, true, canary)
		t.Logf("%-20s %-8s without=%v with=%v", target, vector, free, locked)
		if free {
			leakable++
		}
		if locked {
			t.Errorf("%s leaked through %s", target, vector)
		}
	}
	if expectLeak && leakable != len(vectors) {
		t.Errorf("%s: only %d vectors leak without Landlock", target, leakable)
	}
}

func leaks(t *testing.T, source string, landlocked bool, canary string) bool {
	t.Helper()
	workspace := newWorkspace(t)
	if err := os.WriteFile(filepath.Join(workspace, "main.c"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	result := run(t, workspace, Spec{Rules: compilerRules(workspace), Landlock: landlocked, Argv: compileArgv()})
	object, err := os.ReadFile(filepath.Join(workspace, "main.o"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return bytes.Contains([]byte(result.output), []byte(canary)) || bytes.Contains(object, []byte(canary))
}
