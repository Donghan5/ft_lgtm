#include <stdio.h>

int	main(void)
{
	printf("before\n");
	__builtin_trap();
}
