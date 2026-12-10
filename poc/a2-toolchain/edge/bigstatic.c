#include <stdio.h>

#define BUFFER_SIZE 20971520

static char	g_buffer[BUFFER_SIZE];

int	main(void)
{
	g_buffer[5] = 1;
	printf("%d\n", g_buffer[5]);
	return (0);
}
