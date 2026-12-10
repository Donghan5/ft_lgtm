#include <stdio.h>
#include <stdlib.h>

int	main(int argc, char **argv)
{
	printf("%d %d %d\n", argc, argv[0] != NULL, getenv("PATH") == NULL);
	return (0);
}
