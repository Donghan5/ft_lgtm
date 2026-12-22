#include "profiler.h"

#include <errno.h>
#include <poll.h>
#include <unistd.h>
#include <wasmtime.h>

#include "_cgo_export.h"

/* Replaces the trap on the epoch deadline while a profiler is attached: profilerTick decides whether the guest gets one
 * more epoch. */
static wasmtime_error_t *continue_or_stop(const wasmtime_context_t *context, void *data, uint64_t *epoch_delta,
                                          wasmtime_update_deadline_kind_t *kind) {
  (void)context;
  if (!profilerTick((uintptr_t)data))
    return wasmtime_error_new("execution time limit");
  *epoch_delta = 1;
  *kind = WASMTIME_UPDATE_DEADLINE_CONTINUE;
  return NULL;
}

uintptr_t profiler_new(uintptr_t engine, uintptr_t module, uint64_t interval_nanos) {
  wasm_name_t name;
  wasm_name_new_from_string(&name, "guest");
  wasmtime_guestprofiler_modules_t modules = {.name = &name, .mod = (const wasmtime_module_t *)module};
  wasmtime_guestprofiler_t *profiler =
      wasmtime_guestprofiler_new((const wasm_engine_t *)engine, &name, interval_nanos, &modules, 1);
  wasm_name_delete(&name);
  return (uintptr_t)profiler;
}

void profiler_attach(uintptr_t store, uintptr_t handle) {
  wasmtime_store_epoch_deadline_callback((wasmtime_store_t *)store, continue_or_stop, (void *)handle, NULL);
}

void profiler_sample(uintptr_t profiler, uintptr_t store, uint64_t delta_nanos) {
  wasmtime_guestprofiler_sample((wasmtime_guestprofiler_t *)profiler, (const wasmtime_store_t *)store, delta_nanos);
}

void profiler_delete(uintptr_t profiler) { wasmtime_guestprofiler_delete((wasmtime_guestprofiler_t *)profiler); }

/* The descriptor can be in non-blocking mode: the parent created the pipe with the Go runtime. */
static int write_fully(int descriptor, const char *data, size_t size) {
  while (size > 0) {
    ssize_t written = write(descriptor, data, size);
    if (written >= 0) {
      data += written;
      size -= (size_t)written;
    } else if (errno == EAGAIN) {
      struct pollfd ready = {.fd = descriptor, .events = POLLOUT};
      if (poll(&ready, 1, -1) < 0 && errno != EINTR)
        return -1;
    } else if (errno != EINTR) {
      return -1;
    }
  }
  return 0;
}

/* Consumes the profiler, whether or not it succeeds. */
int profiler_write(uintptr_t profiler, int descriptor) {
  wasm_byte_vec_t profile;
  wasmtime_error_t *error = wasmtime_guestprofiler_finish((wasmtime_guestprofiler_t *)profiler, &profile);
  if (error != NULL) {
    wasmtime_error_delete(error);
    return -1;
  }
  int status = write_fully(descriptor, profile.data, profile.size);
  wasm_byte_vec_delete(&profile);
  return status;
}
