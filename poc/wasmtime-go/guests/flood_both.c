#include <stdio.h>

int	main(void)
{
	while (1)
	{
		fprintf(stdout, "out\n");
		fflush(stdout);
		fprintf(stderr, "err\n");
	}
}
