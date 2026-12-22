#include <stdio.h>
#include <stddef.h>
static char heap[65536]; static size_t used; static int calls;
void *malloc(size_t n) { calls++; void *p = heap + used; used += (n + 15) & ~15; return used <= sizeof heap ? p : 0; }
void free(void *p) { (void)p; }
void *calloc(size_t a, size_t b) { return malloc(a * b); }
void *realloc(void *p, size_t n) { (void)p; return malloc(n); }
int main(void) { char *volatile p = malloc(10); p[0] = 'x'; printf("%c calls %d\n", p[0], calls); }
