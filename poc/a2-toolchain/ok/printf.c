#include <stdio.h>

int	main(void)
{
	printf("hello %d %.3f %s\n", 42, 3.14159, "wasi");
	fprintf(stderr, "err\n");
	return (0);
}
