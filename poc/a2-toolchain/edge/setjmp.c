#include <setjmp.h>

int	main(void)
{
	jmp_buf	environment;

	return (setjmp(environment));
}
