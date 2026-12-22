#include <stdio.h>
#include <time.h>

int main(void) {
  struct timespec now;
  unsigned ok = 0;
  for (int i = 0; i < 2000000; i++)
    ok += clock_gettime(CLOCK_MONOTONIC, &now) == 0;
  printf("%u\n", ok);
}
