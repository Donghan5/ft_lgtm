#include <signal.h>

int	main(void)
{
	return (raise(SIGABRT));
}
