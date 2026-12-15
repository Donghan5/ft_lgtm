// Calls itself without end until the stack overflows.
#include <stdio.h>

static volatile unsigned depth = 0;

static unsigned dive(void)
{
    depth++;
    unsigned below = dive();
    return below ^ depth;
}

int main(void)
{
    printf("diving\n");
    fflush(stdout);
    printf("%u\n", dive());
    return 0;
}
