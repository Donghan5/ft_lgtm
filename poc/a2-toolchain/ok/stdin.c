#include <stdio.h>

int	main(void)
{
	int	number;
	int	matched_count;

	number = -1;
	matched_count = scanf("%d", &number);
	printf("%d %d\n", matched_count, number);
	return (0);
}
