#include <unistd.h>

#define OUTPUT_CAP 10240

int	main(void)
{
	static char	bytes[OUTPUT_CAP];

	return (write(STDOUT_FILENO, bytes, OUTPUT_CAP) != OUTPUT_CAP);
}
