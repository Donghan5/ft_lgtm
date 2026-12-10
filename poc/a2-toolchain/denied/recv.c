#include <sys/socket.h>

int	main(void)
{
	char	buffer[4];

	return ((int)recv(3, buffer, sizeof(buffer), 0));
}
