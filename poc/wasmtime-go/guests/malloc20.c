#include <stdio.h>
#include <stdlib.h>

#define REQUEST_SIZE 20971520

int	main(void)
{
	char *volatile	bytes;

	bytes = malloc(REQUEST_SIZE);
	printf("%d\n", bytes == NULL);
	return (0);
}
