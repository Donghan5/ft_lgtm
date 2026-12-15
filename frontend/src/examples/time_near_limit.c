// Computes for 4 s and finishes inside the 5 s time limit.
#include <stdio.h>
#include <time.h>

int main(void)
{
    unsigned long long steps = 0;
    unsigned value = 1;
    while (clock() < 4 * CLOCKS_PER_SEC) {
        for (int i = 0; i < 100000; i++) {
            value = value * 1664525u + 1013904223u;
        }
        steps += 100000;
    }
    printf("%s, last value %u\n", steps > 0 ? "finished in time" : "no work done", value);
    return 0;
}
