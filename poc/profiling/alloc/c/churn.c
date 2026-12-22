#include <stdio.h>
#include <stdlib.h>
int main(void){ unsigned s=0; for(int i=0;i<3000000;i++){ unsigned*volatile p=malloc(16+i%64); if(!p) return 1; *p=i; s+=*p; free(p);} printf("%u\n",s);}
