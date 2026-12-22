#include <stddef.h>
#include <stdint.h>
extern struct { uint64_t count, bytes; } lgtm_allocations;
static void add(size_t n) { lgtm_allocations.count++; lgtm_allocations.bytes += n; }
int __real_posix_memalign(void **, size_t, size_t); int __wrap_posix_memalign(void **p, size_t a, size_t n) { int e = __real_posix_memalign(p, a, n); if (!e) add(n); return e; }
