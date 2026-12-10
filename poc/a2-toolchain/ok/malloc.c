#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define INITIAL_SIZE 1048576
#define GROWN_SIZE 2097152

int	main(void)
{
	char	*buffer;
	char	*grown;

	buffer = malloc(INITIAL_SIZE);
	if (!buffer)
		return (1);
	memset(buffer, 'x', INITIAL_SIZE);
	grown = realloc(buffer, GROWN_SIZE);
	if (!grown)
	{
		free(buffer);
		return (2);
	}
	printf("%c\n", grown[1000]);
	free(grown);
	return (0);
}
