#include <stddef.h>
#include <stdint.h>
extern struct { uint64_t count, bytes; } lgtm_allocations;
static void add(size_t n) { lgtm_allocations.count++; lgtm_allocations.bytes += n; }
void *__real_calloc(size_t, size_t); void *__wrap_calloc(size_t a, size_t b) { void *p = __real_calloc(a, b); if (p) add(a * b); return p; }
