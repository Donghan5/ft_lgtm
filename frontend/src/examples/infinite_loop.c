// Never ends: stopped at the 5 s time limit.
#include <stdio.h>

int main(void)
{
    volatile unsigned long long steps = 0;
    printf("counting forever\n");
    fflush(stdout);
    while (1) {
        steps++;
    }
}
