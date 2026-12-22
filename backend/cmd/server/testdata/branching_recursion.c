#include <stdio.h>

/* Hostile case: every descent takes a new path through two functions, so no two samples share their stack. */
static unsigned state = 1;

static unsigned next(void) {
  state ^= state << 13;
  state ^= state >> 17;
  return state ^= state << 5;
}

static unsigned right(unsigned depth);

__attribute__((noinline)) static unsigned left(unsigned depth) {
  volatile unsigned frame[4] = {depth};
  unsigned below = depth == 0 ? 0 : next() & 1 ? left(depth - 1) : right(depth - 1);
  return below + frame[0];
}

__attribute__((noinline)) static unsigned right(unsigned depth) {
  volatile unsigned frame[4] = {depth, 1};
  unsigned below = depth == 0 ? 0 : next() & 1 ? left(depth - 1) : right(depth - 1);
  return below + frame[1];
}

int main(void) {
  unsigned sum = 0;
  for (;;)
    sum += left(5000);
  printf("%u\n", sum);
}
