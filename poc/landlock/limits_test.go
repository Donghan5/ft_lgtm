package landlock

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	helloSource = "#include <stdio.h>\nint main(void){puts(\"hi\");}\n"
	reptBomb    = "__asm__(\".section .data.b,\\\"\\\",@\\nb:\\n.rept 100000000\\n.int32 1\\n.endr\\n.size b,.-b\\n\");int main(void){}\n"
	arrayBomb   = "char a[400000000]={1};int main(void){return a[5];}\n"
)

func TestResourceUse(t *testing.T) {
	sources := map[string]string{"hello": helloSource}
	for _, name := range []string{"ok/mathstr", "ok/printf", "edge/bigstatic"} {
		source, err := os.ReadFile(filepath.Join(fixtures, name+".c"))
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = string(source)
	}
	var many strings.Builder
	many.WriteString("#include <stdio.h>\n")
	for i := range 2000 {
		many.WriteString(strings.ReplaceAll("int fN(int a){for(int i=0;i<a;i++)a+=i*a;return printf(\"%d\",a);}\n", "N", strconv.Itoa(i)))
	}
	many.WriteString("int main(void){return f0(1);}\n")
	sources["2000 functions"] = many.String()
	sources["bomb .rept"] = reptBomb
	sources["bomb macro"] = macroBomb()
	sources["bomb array"] = arrayBomb
	for name, source := range sources {
		result := buildC(t, source, true, Limits{})
		t.Logf("%-16s source=%dB compile: status=%d signal=%v cpu=%v peak=%+vMB wall=%v | link: status=%d cpu=%v peak=%+vMB",
			name, len(source), result.compile.status, result.compile.signal, result.compile.cpu, result.compile.peak,
			result.compile.elapsed, result.link.status, result.link.cpu, result.link.peak)
	}
}

func macroBomb() string {
	var source strings.Builder
	source.WriteString("#define A0 x+=1;\n")
	for i := 1; i <= 8; i++ {
		previous := "A" + strconv.Itoa(i-1) + " "
		source.WriteString("#define A" + strconv.Itoa(i) + " " + strings.Repeat(previous, 10) + "\n")
	}
	source.WriteString("int main(void){volatile int x=0;A6 return x;}\n")
	return source.String()
}

func TestLimitLevels(t *testing.T) {
	const mega = 1 << 20
	for _, size := range []uint64{64, 96, 128, 160, 192, 256, 384} {
		logLevel(t, "AS MB", size, Limits{AddressBytes: size * mega})
	}
	for _, size := range []uint64{4, 8, 16, 32, 64, 128} {
		logLevel(t, "DATA MB", size, Limits{DataBytes: size * mega})
	}
	for _, count := range []uint64{8, 12, 16, 20, 24, 32, 64} {
		logLevel(t, "NPROC", count, Limits{Processes: count})
	}
	for _, count := range []uint64{4, 8, 16} {
		logLevel(t, "NOFILE", count, Limits{OpenFiles: count})
	}
}

func logLevel(t *testing.T, name string, value uint64, limits Limits) {
	t.Helper()
	passed := 0
	last := ""
	for range 5 {
		result := buildC(t, helloSource, true, limits)
		if len(result.wasm) > 0 && result.link.status == 0 {
			passed++
			continue
		}
		last = strings.TrimSpace(result.compile.output + result.link.output)
	}
	t.Logf("%-7s %5d: %d/5 %.160q", name, value, passed, last)
}

func TestLimitsStopAbuse(t *testing.T) {
	const mega = 1 << 20
	const array = "char a[200000000]={1};int main(void){return a[5];}\n"
	cases := []struct {
		name, source string
		limits       Limits
		stopped      func(outcome) bool
	}{
		{"cpu", macroBomb(), Limits{CPUSeconds: 1}, func(result outcome) bool {
			return result.signal == syscall.SIGKILL && result.cpu > 900*time.Millisecond && result.cpu < 2*time.Second
		}},
		{"address space", macroBomb(), Limits{AddressBytes: 256 * mega}, func(result outcome) bool {
			return result.peak.virtualMB <= 256 && strings.Contains(result.output, "out of memory")
		}},
		{"data", macroBomb(), Limits{DataBytes: 256 * mega}, func(result outcome) bool {
			return result.peak.residentMB < 400 && strings.Contains(result.output, "out of memory")
		}},
		{"file size", array, Limits{FileBytes: 16 * mega}, func(result outcome) bool {
			return result.status == 1 && strings.Contains(result.output, "IO failure on output stream")
		}},
	}
	for _, test := range cases {
		free := buildC(t, test.source, true, Limits{}).compile
		limited := buildC(t, test.source, true, test.limits).compile
		t.Logf("%-14s without: status=%d timedOut=%v peak=%+v | with: status=%d signal=%v timedOut=%v cpu=%v peak=%+v output=%.200q",
			test.name, free.status, free.timedOut, free.peak, limited.status, limited.signal, limited.timedOut,
			limited.cpu, limited.peak, limited.output)
		if limited.timedOut || limited.status == helperFailed || !test.stopped(limited) {
			t.Errorf("%s: the limit itself did not stop the compiler: %.2000s", test.name, limited.output)
		}
		if test.stopped(free) {
			t.Errorf("%s: the control stopped the same way", test.name)
		}
	}
}

func TestFileSizeBoundary(t *testing.T) {
	const mega = 1 << 20
	for size, fits := range map[int]bool{15: true, 17: false} {
		source := "char a[" + strconv.Itoa(size*mega) + "]={1};int main(void){return a[5];}\n"
		result := buildC(t, source, true, Limits{FileBytes: 16 * mega}).compile
		t.Logf("%d MB object under a 16 MB limit: status=%d", size, result.status)
		if (result.status == 0) != fits || result.timedOut {
			t.Errorf("%d MB: %+v", size, result)
		}
	}
}

func candidateLimits() Limits {
	const mega = 1 << 20
	return Limits{CPUSeconds: 15, DataBytes: 1024 * mega, FileBytes: 16 * mega, OpenFiles: 64, Processes: 64}
}

func TestCandidateLimitsKeepBuilds(t *testing.T) {
	for path, source := range fixtureSources(t) {
		requireSameBuild(t, path, buildC(t, source, true, Limits{}), buildC(t, source, true, candidateLimits()))
	}
}

func TestCandidateLimitsStopBombs(t *testing.T) {
	limits := candidateLimits()
	cpuExhausted := func(result outcome) bool {
		return result.signal == syscall.SIGKILL && result.cpu > time.Duration(limits.CPUSeconds)*time.Second*9/10
	}
	for _, test := range []struct {
		name, source string
		stopped      func(outcome) bool
	}{
		{"rept", reptBomb, cpuExhausted},
		{"macro", macroBomb(), cpuExhausted},
		{"array", arrayBomb, func(result outcome) bool {
			return result.status == 1 && strings.Contains(result.output, "IO failure on output stream")
		}},
	} {
		result := buildC(t, test.source, true, limits).compile
		t.Logf("bomb %-6s status=%d signal=%v wall=%v peak=%+vMB leaks-path=%v", test.name, result.status,
			result.signal, result.elapsed, result.peak, strings.Contains(result.output, "/opt/"))
		if result.timedOut || !test.stopped(result) {
			t.Errorf("%s was not stopped by its limit: %s", test.name, result.output)
		}
	}
}

func TestHelperStartsReliably(t *testing.T) {
	const (
		gigabyte = 1 << 30
		attempts = 500
	)
	for _, test := range []struct {
		name     string
		limits   Limits
		reliable bool
	}{
		{"address space 1 GB", Limits{AddressBytes: gigabyte}, false},
		{"data 1 GB", Limits{DataBytes: gigabyte}, true},
	} {
		workspace := newWorkspace(t)
		spec := Spec{Rules: compilerRules(workspace), Landlock: true, Limits: test.limits, Argv: []string{clang, "--version"}}
		failed := 0
		for range attempts {
			if run(t, workspace, spec).status != 0 {
				failed++
			}
		}
		t.Logf("%s: %d of %d starts failed", test.name, failed, attempts)
		if test.reliable && failed > 0 {
			t.Errorf("%s is not reliable", test.name)
		}
	}
}
