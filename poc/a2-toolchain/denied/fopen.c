#include <stdio.h>

int	main(void)
{
	FILE	*file;

	file = fopen("/etc/passwd", "r");
	printf("%d\n", file != NULL);
	return (0);
}
