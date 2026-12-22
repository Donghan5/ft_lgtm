/* Linked into C and Rust guests by backend/internal/compiler/allocations.go, which wraps these functions with
 * wasm-ld --wrap. Counts successful allocations and the bytes they asked for; internal/wasm reads __lgtm_allocations
 * after the run. The leading underscores keep the name out of the reach of guests: C reserves such names. */
#include <stddef.h>
#include <stdint.h>

struct {
  uint64_t count;
  uint64_t bytes;
} __lgtm_allocations;

void *__real_malloc(size_t size);
void *__real_calloc(size_t count, size_t size);
void *__real_realloc(void *pointer, size_t size);
void *__real_aligned_alloc(size_t alignment, size_t size);
int __real_posix_memalign(void **pointer, size_t alignment, size_t size);

static void *counted(void *pointer, size_t size) {
  if (pointer != NULL) {
    __lgtm_allocations.count++;
    __lgtm_allocations.bytes += size;
  }
  return pointer;
}

void *__wrap_malloc(size_t size) { return counted(__real_malloc(size), size); }

void *__wrap_calloc(size_t count, size_t size) { return counted(__real_calloc(count, size), count * size); }

void *__wrap_realloc(void *pointer, size_t size) { return counted(__real_realloc(pointer, size), size); }

void *__wrap_aligned_alloc(size_t alignment, size_t size) {
  return counted(__real_aligned_alloc(alignment, size), size);
}

int __wrap_posix_memalign(void **pointer, size_t alignment, size_t size) {
  int error = __real_posix_memalign(pointer, alignment, size);
  if (error == 0)
    counted(*pointer, size);
  return error;
}
