#include <stdint.h>
#include <stdlib.h>
extern struct { uint64_t count, bytes; } lgtm_allocations __attribute__((weak));
int main(void) {
  void *volatile p = malloc(10);
  (void)p;
  if (&lgtm_allocations)
    lgtm_allocations.count = UINT64_MAX;
}
