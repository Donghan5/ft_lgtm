// Reports an error on stderr and exits with a non-zero code.
#include <stdio.h>

int main(void)
{
    printf("reading settings\n");
    fprintf(stderr, "error: no settings found\n");
    return 3;
}
