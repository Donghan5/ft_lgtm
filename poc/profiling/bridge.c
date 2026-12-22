#include "bridge.h"
#include "_cgo_export.h"
#include <stdlib.h>
#include <string.h>
#include <time.h>

/* The callback replaces the trap on the epoch deadline: goTick decides whether the guest goes on for one more tick. */
static wasmtime_error_t *on_epoch(const wasmtime_context_t *context, void *data, uint64_t *delta,
                                  wasmtime_update_deadline_kind_t *kind) {
  (void)context;
  if (!goTick((uintptr_t)data))
    return wasmtime_error_new("execution limit");
  *delta = 1;
  *kind = WASMTIME_UPDATE_DEADLINE_CONTINUE;
  return NULL;
}

void profiler_attach(void *store, uintptr_t handle) {
  wasmtime_store_epoch_deadline_callback(store, on_epoch, (void *)handle, NULL);
}

void *profiler_new(void *engine, void *module, const char *name, uint64_t interval_nanos) {
  wasm_name_t label;
  wasm_byte_vec_new(&label, strlen(name), name);
  wasmtime_guestprofiler_modules_t modules = {.name = &label, .mod = module};
  void *profiler = wasmtime_guestprofiler_new(engine, &label, interval_nanos, &modules, 1);
  wasm_byte_vec_delete(&label);
  return profiler;
}

void profiler_sample(void *profiler, void *store, uint64_t delta_nanos) {
  wasmtime_guestprofiler_sample(profiler, store, delta_nanos);
}

char *profiler_finish(void *profiler, size_t *size) {
  wasm_byte_vec_t out;
  wasmtime_error_t *error = wasmtime_guestprofiler_finish(profiler, &out);
  if (error != NULL) {
    wasmtime_error_delete(error);
    return NULL;
  }
  char *copy = malloc(out.size);
  if (copy != NULL)
    memcpy(copy, out.data, out.size);
  *size = out.size;
  wasm_byte_vec_delete(&out);
  return copy;
}

uint64_t thread_cpu_nanos(void) {
  struct timespec now;
  clock_gettime(CLOCK_THREAD_CPUTIME_ID, &now);
  return (uint64_t)now.tv_sec * 1000000000u + (uint64_t)now.tv_nsec;
}
