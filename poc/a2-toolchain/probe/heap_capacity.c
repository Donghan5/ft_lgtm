#include <stdio.h>
#include <stdlib.h>

#define BLOCK_SIZE 65536
#define BLOCK_KIB 64

int	main(void)
{
	size_t	block_count;
	char	*block;

	block_count = 0;
	block = malloc(BLOCK_SIZE);
	while (block)
	{
		block[0] = 1;
		block_count++;
		block = malloc(BLOCK_SIZE);
	}
	printf("%zu KiB\n", block_count * BLOCK_KIB);
	return (0);
}
