#include <string.h>

#define BUFFER_SIZE 8388608

int	main(void)
{
	static char	buffer[BUFFER_SIZE];

	while (1)
	{
		memset(buffer, 1, BUFFER_SIZE);
		__asm__ volatile("" : : "r"(buffer) : "memory");
	}
}
