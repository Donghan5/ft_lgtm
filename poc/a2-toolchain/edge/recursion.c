#include <stdio.h>

#define FRAME_PADDING 64
#define RECURSION_DEPTH 5000

static int	count_frames(int remaining)
{
	volatile char	padding[FRAME_PADDING];

	padding[0] = (char)remaining;
	if (remaining == 0)
		return (0);
	return (padding[0] - padding[0] + 1 + count_frames(remaining - 1));
}

int	main(void)
{
	printf("%d\n", count_frames(RECURSION_DEPTH));
	return (0);
}
