// Needs 12 MB of static memory: refused by the 10 MB memory limit before it starts.
#include <stdio.h>

static char buffer[12 * 1024 * 1024];

int main(void)
{
    volatile char *last = &buffer[sizeof buffer - 1];
    *last = 1;
    printf("this line is never reached: %d\n", *last);
    return 0;
}
