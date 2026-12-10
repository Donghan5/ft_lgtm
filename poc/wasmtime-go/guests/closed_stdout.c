#include <stdio.h>
#include <unistd.h>

int	main(void)
{
	int	result;

	close(STDOUT_FILENO);
	result = (int)write(STDOUT_FILENO, "x", 1);
	fprintf(stderr, "%d\n", result);
	return (0);
}
