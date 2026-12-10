#include <unistd.h>

#define HUGE_SIZE 8388608

int	main(void)
{
	static char	bytes[HUGE_SIZE];

	write(STDOUT_FILENO, bytes, HUGE_SIZE);
	return (0);
}
