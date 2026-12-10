#include <sched.h>
#include <stdio.h>

int	main(void)
{
	printf("%d\n", sched_yield());
	return (0);
}
