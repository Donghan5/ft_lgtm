#include <stdio.h>

#define ELEMENT_COUNT 100000

static int	g_guard = 7;

int	main(void)
{
	volatile int	elements[ELEMENT_COUNT];
	int			index;

	index = 0;
	while (index < ELEMENT_COUNT)
	{
		elements[index] = index;
		index++;
	}
	printf("%d %d\n", elements[ELEMENT_COUNT - 1], g_guard);
	return (0);
}
