#include <stddef.h>
#include <stdint.h>

/* Objects of the binding arrive as integers, so the Go side needs no unsafe pointers. */
uintptr_t profiler_new(uintptr_t engine, uintptr_t module, uint64_t interval_nanos);
void profiler_attach(uintptr_t store, uintptr_t handle);
void profiler_sample(uintptr_t profiler, uintptr_t store, uint64_t delta_nanos);
int profiler_write(uintptr_t profiler, int descriptor);
void profiler_delete(uintptr_t profiler);
