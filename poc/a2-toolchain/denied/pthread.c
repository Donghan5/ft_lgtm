#include <pthread.h>
#include <stddef.h>

static void	*return_argument(void *argument)
{
	return (argument);
}

int	main(void)
{
	pthread_t	thread;

	return (pthread_create(&thread, NULL, return_argument, NULL));
}
