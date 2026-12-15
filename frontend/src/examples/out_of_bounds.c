// Reads far outside the program's memory.
#include <stdio.h>

int main(void)
{
    volatile unsigned address = 0x7ffffff0;
    printf("reading address 0x%x\n", address);
    fflush(stdout);
    printf("%d\n", *(volatile int *)address);
    return 0;
}
