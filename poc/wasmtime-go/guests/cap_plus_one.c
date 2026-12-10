#include <unistd.h>

#define OUTPUT_CAP 10240

int	main(void)
{
	static char	bytes[OUTPUT_CAP];

	write(STDOUT_FILENO, bytes, OUTPUT_CAP);
	write(STDERR_FILENO, bytes, 1);
	return (0);
}
