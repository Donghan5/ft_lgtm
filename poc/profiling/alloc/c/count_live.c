#include <malloc.h>
#include <stddef.h>
#include <stdint.h>

struct { uint32_t magic, live, peak, count; uint64_t total; } ft_alloc = {0x414c4f43, 0, 0, 0, 0};

void *__real_malloc(size_t); void *__real_calloc(size_t, size_t); void *__real_realloc(void *, size_t);
void *__real_aligned_alloc(size_t, size_t); int __real_posix_memalign(void **, size_t, size_t); void __real_free(void *);

static void *add(void *p) {
  if (p == NULL) return p;
  uint32_t n = malloc_usable_size(p);
  ft_alloc.count++; ft_alloc.total += n; ft_alloc.live += n;
  if (ft_alloc.live > ft_alloc.peak) ft_alloc.peak = ft_alloc.live;
  return p;
}
static uint32_t size(void *p) { return p == NULL ? 0 : malloc_usable_size(p); }
void *__wrap_malloc(size_t n) { return add(__real_malloc(n)); }
void *__wrap_calloc(size_t a, size_t b) { return add(__real_calloc(a, b)); }
void *__wrap_aligned_alloc(size_t a, size_t n) { return add(__real_aligned_alloc(a, n)); }
int __wrap_posix_memalign(void **p, size_t a, size_t n) { int e = __real_posix_memalign(p, a, n); if (e == 0) add(*p); return e; }
void *__wrap_realloc(void *p, size_t n) {
  uint32_t old = size(p); void *q = __real_realloc(p, n);
  if (q != NULL || n == 0) ft_alloc.live -= old;
  return add(q);
}
void __wrap_free(void *p) { ft_alloc.live -= size(p); __real_free(p); }
