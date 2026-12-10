#include <stdio.h>

int	main(void)
{
	setvbuf(stdout, NULL, _IONBF, 0);
	fflush(NULL);
	fclose(stdin);
	puts("ok");
	return (0);
}
