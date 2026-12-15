// Writes exactly 10,240 bytes: one more byte would exceed the output limit.
#include <stdio.h>

int main(void)
{
    for (int line = 1; line <= 160; line++) {
        printf("%03d %.*s\n", line, 59, "................................................................");
    }
    return 0;
}
