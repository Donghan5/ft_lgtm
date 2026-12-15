// Does not compile: an undeclared variable and a missing semicolon.
#include <stdio.h>

int main(void)
{
    int total = 40 + missing
    printf("%d\n", total);
    return 0;
}
