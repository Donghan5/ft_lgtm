#include <stdio.h>

__attribute__((noinline)) static unsigned mix(unsigned x) {
  for (int i = 0; i < 400; i++)
    x = x * 1664525u + 1013904223u + (x >> 7);
  return x;
}

static unsigned collatz(unsigned n) {
  unsigned steps = 0;
  for (unsigned long long x = n; x != 1; steps++)
    x = x % 2 ? 3 * x + 1 : x / 2;
  return steps;
}

int main(void) {
  unsigned hash = 1, longest = 0;
  for (int i = 0; i < 300000; i++)
    hash = mix(hash);
  for (unsigned n = 1; n < 700000; n++) {
    unsigned steps = collatz(n);
    longest = steps > longest ? steps : longest;
  }
  printf("%u %u\n", hash, longest);
}
