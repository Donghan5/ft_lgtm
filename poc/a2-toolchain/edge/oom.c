#include <stdio.h>
#include <stdlib.h>

#define BUFFER_SIZE 20971520

int	main(void)
{
	printf("%d\n", malloc(BUFFER_SIZE) == NULL);
	return (0);
}
