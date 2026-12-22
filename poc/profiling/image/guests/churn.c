#include <stdio.h>
#include <stdlib.h>
int main(void) {
  unsigned sum = 0;
  for (int i = 0; i < 3000000; i++) {
    char *volatile p = malloc(16 + i % 64);
    p[0] = (char)i;
    sum += (unsigned char)p[0];
    free(p);
  }
  printf("%u\n", sum);
}
