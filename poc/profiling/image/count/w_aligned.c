#include <stddef.h>
#include <stdint.h>
extern struct { uint64_t count, bytes; } lgtm_allocations;
static void add(size_t n) { lgtm_allocations.count++; lgtm_allocations.bytes += n; }
void *__real_aligned_alloc(size_t, size_t); void *__wrap_aligned_alloc(size_t a, size_t n) { void *p = __real_aligned_alloc(a, n); if (p) add(n); return p; }
