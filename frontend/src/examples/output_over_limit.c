// Writes 10,241 bytes: one byte more than the output limit allows.
#include <stdio.h>

int main(void)
{
    for (int line = 1; line <= 160; line++) {
        printf("%03d %.*s\n", line, 59, "................................................................");
    }
    printf("!");
    return 0;
}
