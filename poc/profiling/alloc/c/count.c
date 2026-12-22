#include <stddef.h>
#include <stdint.h>
struct { uint32_t magic, live, peak, count; uint64_t total; } ft_alloc = {0x414c4f43, 0, 0, 0, 0};
void *__real_malloc(size_t); void *__real_calloc(size_t, size_t); void *__real_realloc(void *, size_t);
void *__real_aligned_alloc(size_t, size_t); int __real_posix_memalign(void **, size_t, size_t);
static void *add(void *p, size_t n) { if (p) { ft_alloc.count++; ft_alloc.total += n; } return p; }
void *__wrap_malloc(size_t n) { return add(__real_malloc(n), n); }
void *__wrap_calloc(size_t a, size_t b) { return add(__real_calloc(a, b), a * b); }
void *__wrap_realloc(void *p, size_t n) { return add(__real_realloc(p, n), n); }
void *__wrap_aligned_alloc(size_t a, size_t n) { return add(__real_aligned_alloc(a, n), n); }
int __wrap_posix_memalign(void **p, size_t a, size_t n) { int e = __real_posix_memalign(p, a, n); if (!e) add(*p, n); return e; }
