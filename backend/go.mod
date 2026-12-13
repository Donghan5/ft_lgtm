module ft_lgtm/backend

go 1.27

require (
	github.com/bytecodealliance/wasmtime-go/v51 v51.0.0
	go.uber.org/goleak v1.3.0
	golang.org/x/sys v0.50.0
)

// The published v51.0.0 bundles a Wasmtime with two critical sandbox escapes. wasmtime-binding.sh installs
// the same binding with the patched 51.0.1 library here; without it the build fails (poc/wasmtime-go/RESULTS.md §6).
replace github.com/bytecodealliance/wasmtime-go/v51 v51.0.0 => ./third_party/wasmtime-go
