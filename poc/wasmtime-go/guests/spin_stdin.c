#include <unistd.h>

int	main(void)
{
	char	byte;

	while (1)
		read(STDIN_FILENO, &byte, 1);
}
