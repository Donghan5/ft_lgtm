#include <stdio.h>
#include <stdlib.h>
#include <time.h>
#include <unistd.h>

int	main(void)
{
	unsigned char	entropy[8];

	srand((unsigned int)time(NULL));
	if (getentropy(entropy, sizeof(entropy)) != 0)
		return (1);
	printf("%d\n", rand() >= 0);
	return (0);
}
