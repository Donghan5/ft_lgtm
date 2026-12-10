#include <wasi/api.h>

#define BUFFER_SIZE 8388608

int	main(void)
{
	static unsigned char	buffer[BUFFER_SIZE];

	while (1)
		(void)__wasi_random_get(buffer, BUFFER_SIZE);
}
