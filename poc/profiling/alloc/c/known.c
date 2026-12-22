#include <stdio.h>
#include <stdlib.h>
int main(void){ void*volatile a=malloc(1000),*volatile b=calloc(10,100); a=realloc(a,5000); free(b); void*volatile c=malloc(100000); free(c); printf("%p\n",a); return 0;}
