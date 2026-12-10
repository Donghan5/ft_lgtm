#include <errno.h>
#include <stdio.h>
#include <unistd.h>

int	main(void)
{
	const int	result = (int)write(7, "x", 1);

	printf("%d %d\n", result, errno == EBADF);
	return (0);
}
