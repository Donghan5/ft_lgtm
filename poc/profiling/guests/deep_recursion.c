#include <stdio.h>

/* Worst case for the profiler: deep stacks that differ in every sample. The frame's array keeps the calls from being
 * turned into a loop. */
__attribute__((noinline)) static unsigned descend(unsigned depth, unsigned *above) {
  volatile unsigned frame[4] = {depth, *above, 0, 0};
  for (unsigned i = 0; i < 40; i++)
    frame[2] += frame[0] * i;
  unsigned below = depth == 0 ? 0 : descend(depth - 1, (unsigned *)&frame[2]);
  return below + frame[2];
}

int main(void) {
  unsigned sum = 0;
  for (int round = 0; round < 1000000; round++)
    sum += descend(5000, &sum);
  printf("%u\n", sum);
}
