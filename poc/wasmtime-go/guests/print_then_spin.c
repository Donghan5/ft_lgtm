#include <stdio.h>

int	main(void)
{
	printf("before\n");
	while (1)
		__asm__ volatile("");
}
