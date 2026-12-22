package main

import (
	"encoding/binary"
	"fmt"
	"github.com/bytecodealliance/wasmtime-go/v51"
	"os"
	"sort"
	"time"
)

func run(b []byte) (time.Duration, string, []string) {
	c := wasmtime.NewConfig()
	c.SetStrategy(2)
	c.SetEpochInterruption(true)
	e := wasmtime.NewEngineWithConfig(c)
	l := wasmtime.NewLinker(e)
	l.AllowShadowing(true)
	l.DefineWasi()
	l.FuncWrap("wasi_snapshot_preview1", "fd_write", writeGuestOutput)
	m, err := wasmtime.NewModule(e, b)
	if err != nil {
		panic(err)
	}
	var imports []string
	for _, i := range m.Imports() {
		imports = append(imports, *i.Name())
	}
	sort.Strings(imports)
	o := newCappedOutput(10240)
	s := wasmtime.NewStoreWithData(e, o)
	w := wasmtime.NewWasiConfig()
	w.SetArgv([]string{"main"})
	s.SetWasi(w)
	s.Limiter(10<<20, 10000, 1, 1, 1)
	s.SetEpochDeadline(1000)
	i, err := l.Instantiate(s, m)
	if err != nil {
		return 0, err.Error(), imports
	}
	t := time.Now()
	_, err = i.GetFunc(s, "_start").Call(s)
	d := time.Since(t)
	r := fmt.Sprintf("%.12q err=%t mem=%d", o.stdout, err != nil, i.GetExport(s, "memory").Memory().DataSize(s))
	if g := i.GetExport(s, "ft_alloc"); g != nil {
		at := g.Global().Get(s).I32()
		p, ok := guestSlice(i.GetExport(s, "memory").Memory().UnsafeData(s), uint32(at), 24)
		if ok {
			r += fmt.Sprintf(" live=%d peak=%d count=%d total=%d", binary.LittleEndian.Uint32(p[4:]), binary.LittleEndian.Uint32(p[8:]), binary.LittleEndian.Uint32(p[12:]), binary.LittleEndian.Uint64(p[16:]))
		}
	}
	if g := i.GetExport(s, "ft_alloc_count"); g != nil {
		n, _ := g.Func().Call(s)
		t, _ := i.GetFunc(s, "ft_alloc_total").Call(s)
		r += fmt.Sprintf(" count=%d total=%d", n, t)
	}
	if p, ok := guestSlice(i.GetExport(s, "memory").Memory().UnsafeData(s), 8192, 24); ok && binary.LittleEndian.Uint64(p) == 0x474f414c {
		r += fmt.Sprintf(" count=%d total=%d", binary.LittleEndian.Uint64(p[8:]), binary.LittleEndian.Uint64(p[16:]))
	}
	return d, r, imports
}
func main() {
	for _, f := range os.Args[1:] {
		b, _ := os.ReadFile(f)
		var ds []time.Duration
		var r string
		var im []string
		for range 9 {
			var d time.Duration
			d, r, im = run(b)
			ds = append(ds, d)
		}
		sort.Slice(ds, func(a, b int) bool { return ds[a] < ds[b] })
		fmt.Printf("%-34s %7d B %9.2f ms  %s  imports=%d\n", f[len(f)-min(len(f), 34):], len(b), float64(ds[4].Microseconds())/1000, r, len(im))
	}
}
