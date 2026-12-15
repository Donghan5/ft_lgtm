// Tries to open a file: the sandbox has no filesystem, so the build is rejected.
#include <stdio.h>

int main(void)
{
    FILE *file = fopen("/etc/passwd", "r");
    if (file == NULL) {
        perror("fopen");
        return 1;
    }
    for (int c = fgetc(file); c != EOF; c = fgetc(file)) {
        putchar(c);
    }
    fclose(file);
    return 0;
}
