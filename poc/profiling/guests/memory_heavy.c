#include <stdio.h>
#include <stdlib.h>
#include <string.h>

enum { blocks = 32, size = 256 * 1024 };

__attribute__((noinline)) static unsigned fill(unsigned char *block, int round) {
  unsigned sum = 0;
  for (int pass = 0; pass < 60; pass++)
    for (int i = 0; i < size; i++)
      sum += block[i] = (unsigned char)(i * round + pass);
  return sum;
}

int main(void) {
  unsigned sum = 0;
  for (int i = 0; i < blocks; i++) {
    unsigned char *block = malloc(size);
    if (block == NULL)
      return 1;
    sum += fill(block, i + 1);
  }
  printf("%u\n", sum);
}
