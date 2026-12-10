#include <wasi/api.h>

#define VECTOR_COUNT 1000000

int	main(void)
{
	static __wasi_ciovec_t	vectors[VECTOR_COUNT];
	__wasi_size_t			written;

	while (1)
		(void)__wasi_fd_write(1, vectors, VECTOR_COUNT, &written);
}
