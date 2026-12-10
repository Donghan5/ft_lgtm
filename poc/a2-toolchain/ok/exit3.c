#include <stdio.h>
#include <stdlib.h>

static void	print_farewell(void)
{
	puts("bye");
}

int	main(void)
{
	atexit(print_farewell);
	exit(3);
}
