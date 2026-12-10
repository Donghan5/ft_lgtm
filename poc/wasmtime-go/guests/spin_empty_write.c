#include <unistd.h>

int	main(void)
{
	while (1)
		write(STDOUT_FILENO, "", 0);
}
