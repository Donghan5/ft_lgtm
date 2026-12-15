// Prints forever: stopped at the 10 kB output limit.
#include <stdio.h>

int main(void)
{
    for (unsigned line = 1;; line++) {
        printf("line %u\n", line);
    }
}
