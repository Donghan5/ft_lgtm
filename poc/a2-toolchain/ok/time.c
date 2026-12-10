#include <stdio.h>
#include <time.h>

#define TM_YEAR_BASE 1900
#define EARLIEST_YEAR 2026

int	main(void)
{
	time_t			now;
	struct timespec	monotonic;
	struct tm		*calendar;

	now = time(NULL);
	if (clock_gettime(CLOCK_MONOTONIC, &monotonic) != 0)
		return (1);
	calendar = gmtime(&now);
	printf("%d\n", calendar->tm_year + TM_YEAR_BASE >= EARLIEST_YEAR);
	return (0);
}
