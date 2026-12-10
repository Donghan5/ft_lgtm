#include <time.h>

int	main(void)
{
	struct timespec	duration;

	duration.tv_sec = 10;
	duration.tv_nsec = 0;
	return (nanosleep(&duration, NULL));
}
