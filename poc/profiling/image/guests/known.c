#include <stdio.h>
#include <stdlib.h>
int main(void) {
  void *volatile a = malloc(1000);
  void *volatile b = calloc(10, 100);
  a = realloc(a, 5000);
  void *volatile c = malloc(100000);
  void *volatile big = malloc(2000000);
  free(a), free(b), free(c), free(big);
  puts("5 allocations, 2107000 bytes");
}
