#include <stdint.h>
#include <wasmtime.h>

void profiler_attach(void *store, uintptr_t handle);
void *profiler_new(void *engine, void *module, const char *name, uint64_t interval_nanos);
void profiler_sample(void *profiler, void *store, uint64_t delta_nanos);
char *profiler_finish(void *profiler, size_t *size);
uint64_t thread_cpu_nanos(void);
