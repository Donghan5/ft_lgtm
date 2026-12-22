#include <stddef.h>
#include <stdint.h>
extern struct { uint64_t count, bytes; } lgtm_allocations;
static void add(size_t n) { lgtm_allocations.count++; lgtm_allocations.bytes += n; }
void *__real_realloc(void *, size_t); void *__wrap_realloc(void *q, size_t n) { void *p = __real_realloc(q, n); if (p) add(n); return p; }
