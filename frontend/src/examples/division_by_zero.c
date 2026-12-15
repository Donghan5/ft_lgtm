// Traps on an integer division by zero. The output written before the trap is kept.
#include <stdio.h>

int main(void)
{
    volatile int divisor = 2;
    while (1) {
        printf("10 / %d = ", divisor);
        fflush(stdout);
        printf("%d\n", 10 / divisor);
        divisor--;
    }
}
