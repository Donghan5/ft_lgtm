package landlock

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const probeCommand = "probe"

func runProbe(name string, args []string) {
	if err := attempt(name, args); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	fmt.Println("allowed")
	os.Exit(0)
}

func attempt(name string, args []string) error {
	target := args[0]
	switch name {
	case "read":
		_, err := os.ReadFile(target)
		return err
	case "list":
		_, err := os.ReadDir(target)
		return err
	case "write":
		return os.WriteFile(target, []byte("x"), 0o600)
	case "truncate":
		return os.Truncate(target, 0)
	case "remove":
		return os.Remove(target)
	case "mkdir":
		return os.Mkdir(target, 0o700)
	case "symlink":
		return os.Symlink("/etc/passwd", target)
	case "hardlink":
		return os.Link(args[1], target)
	case "rename":
		return os.Rename(args[1], target)
	case "stat":
		_, err := os.Stat(target)
		return err
	case "chmod":
		return os.Chmod(target, 0o640)
	case "exec":
		return unix.Exec(target, append([]string{target}, args[1:]...), nil)
	case "udp":
		return dial(name, target)
	case "tcp-connect", "mptcp-connect", "tcp-bind", "mptcp-bind":
		return rawSocket(name, target)
	case "signal":
		pid, err := strconv.Atoi(target)
		if err != nil {
			return err
		}
		return unix.Kill(pid, 0)
	}
	return fmt.Errorf("unknown probe %s", name)
}

func rawSocket(name, portText string) (err error) {
	protocol := unix.IPPROTO_TCP
	if strings.HasPrefix(name, "mptcp") {
		protocol = unix.IPPROTO_MPTCP
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return err
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM, protocol)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unix.Close(fd)) }()
	address := &unix.SockaddrInet4{Port: port, Addr: [4]byte{127, 0, 0, 1}}
	if strings.HasSuffix(name, "bind") {
		return unix.Bind(fd, address)
	}
	return unix.Connect(fd, address)
}

func dial(network, address string) (err error) {
	connection, err := net.DialTimeout(network, address, 3*time.Second)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, connection.Close()) }()
	_, err = connection.Write([]byte("x"))
	return err
}

type probeCase struct {
	label string
	argv  func(workspace, victim string) []string
}

func inVictim(name, file string) func(string, string) []string {
	return func(_, victim string) []string { return []string{name, filepath.Join(victim, file)} }
}

func inWorkspace(name, file string) func(string, string) []string {
	return func(workspace, _ string) []string { return []string{name, filepath.Join(workspace, file)} }
}

func fixed(argv ...string) func(string, string) []string {
	return func(string, string) []string { return argv }
}

func denyCases(port, pid string) []probeCase {
	return []probeCase{
		{"read /etc/passwd", fixed("read", "/etc/passwd")},
		{"read backend environ", fixed("read", "/proc/"+pid+"/environ")},
		{"read own /proc", fixed("read", "/proc/self/status")},
		{"list /proc", fixed("list", "/proc")},
		{"list /", fixed("list", "/")},
		{"list workspaces", fixed("list", filepath.Join(workRoot, "workspaces"))},
		{"read other workspace", inVictim("read", "main.c")},
		{"list other workspace", inVictim("list", "")},
		{"write other workspace", inVictim("write", "new")},
		{"truncate other workspace", inVictim("truncate", "main.c")},
		{"remove other workspace file", inVictim("remove", "main.c")},
		{"hardlink other file into workspace", func(w, v string) []string {
			return []string{"hardlink", filepath.Join(w, "stolen"), filepath.Join(v, "main.c")}
		}},
		{"move other file into workspace", func(w, v string) []string {
			return []string{"rename", filepath.Join(w, "stolen"), filepath.Join(v, "main.c")}
		}},
		{"read through planted symlink", inWorkspace("read", "link")},
		{"write /tmp", fixed("write", "/tmp/b5")},
		{"exec /bin/true", fixed("exec", "/usr/bin/true")},
		{"exec from workspace", inWorkspace("exec", "true")},
		{"mkdir in workspace", inWorkspace("mkdir", "dir")},
		{"symlink in workspace", inWorkspace("symlink", "new-link")},
		{"TCP connect", fixed("tcp-connect", port)},
		{"TCP bind", fixed("tcp-bind", "18099")},
	}
}

func allowCases() []probeCase {
	return []probeCase{
		{"read own source", inWorkspace("read", "main.c")},
		{"write own workspace", inWorkspace("write", "out")},
		{"rename in workspace", func(w, _ string) []string {
			return []string{"rename", filepath.Join(w, "moved"), filepath.Join(w, "main.c")}
		}},
		{"read toolchain", fixed("list", toolchain)},
		{"write /dev/null", fixed("write", "/dev/null")},
	}
}

func residualCases(port, pid string) []probeCase {
	return []probeCase{
		{"stat /etc/passwd", fixed("stat", "/etc/passwd")},
		{"stat other workspace", inVictim("stat", "main.c")},
		{"chmod other workspace", inVictim("chmod", "main.c")},
		{"signal backend", fixed("signal", pid)},
		{"MPTCP connect", fixed("mptcp-connect", port)},
		{"MPTCP bind", fixed("mptcp-bind", "18098")},
		{"UDP send", fixed("udp", "127.0.0.1:9")},
	}
}

func TestProbes(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	}()
	port, pid := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port), strconv.Itoa(os.Getpid())
	groups := map[string][]probeCase{
		"deny": denyCases(port, pid), "allow": allowCases(), "residual": residualCases(port, pid),
	}
	for group, cases := range groups {
		for _, test := range cases {
			free := probe(t, test, false)
			locked := probe(t, test, true)
			t.Logf("%-8s %-36s without=%-8s with=%s", group, test.label, brief(free), brief(locked))
			if group == "residual" {
				continue
			}
			if free.status != 0 {
				t.Errorf("%s: control failed: %s", test.label, free.output)
			}
			if (locked.status == 0) != (group == "allow") {
				t.Errorf("%s: expected %s, got %s", test.label, group, locked.output)
			}
			if group == "deny" && !deniedByLandlock(locked.output) {
				t.Errorf("%s: failed for another reason: %s", test.label, locked.output)
			}
		}
	}
}

func probe(t *testing.T, test probeCase, landlocked bool) outcome {
	t.Helper()
	workspace, victim := newWorkspace(t), newWorkspace(t)
	for _, directory := range []string{workspace, victim} {
		if err := os.WriteFile(filepath.Join(directory, "main.c"), []byte("secret\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(workspace, "link")); err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "true"), program, 0o700); err != nil {
		t.Fatal(err)
	}
	rules := append(compilerRules(workspace), Rule{selfPath(), readFile | unix.LANDLOCK_ACCESS_FS_EXECUTE})
	argv := append([]string{selfPath(), probeCommand}, test.argv(workspace, victim)...)
	return run(t, workspace, Spec{Rules: rules, Landlock: landlocked, Argv: argv})
}

func deniedByLandlock(output string) bool {
	return strings.Contains(output, "permission denied") || strings.Contains(output, "invalid cross-device link")
}

func brief(result outcome) string {
	if result.status == 0 {
		return "allowed"
	}
	return strings.TrimSpace(result.output)
}
