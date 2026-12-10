#include <assert.h>
#include <stdio.h>

#define IMPOSSIBLE_ARGUMENT_COUNT 99

int	main(int argc, char **argv)
{
	(void)argv;
	assert(argc == IMPOSSIBLE_ARGUMENT_COUNT);
	puts("no");
	return (0);
}
