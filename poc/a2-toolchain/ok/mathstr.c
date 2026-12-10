#include <ctype.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static int	compare_ints(const void *left, const void *right)
{
	return (*(const int *)left - *(const int *)right);
}

int	main(void)
{
	int		numbers[3];
	char	text[32];

	numbers[0] = 3;
	numbers[1] = 1;
	numbers[2] = 2;
	qsort(numbers, 3, sizeof(numbers[0]), compare_ints);
	snprintf(text, sizeof(text), "%d%d%d",
		numbers[0], numbers[1], numbers[2]);
	printf("%s %zu %.2f %c %ld\n", text, strlen(text), sqrt(2.0),
		toupper('a'), strtol("12", NULL, 10));
	return (0);
}
