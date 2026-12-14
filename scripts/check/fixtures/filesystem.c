#include <stdio.h>
int main(void) { FILE *file = fopen("/etc/passwd", "r"); return file == NULL; }
