#include <poll.h>

#define POLL_TIMEOUT_MS 1000

int	main(void)
{
	struct pollfd	stdin_poll;

	stdin_poll.fd = 0;
	stdin_poll.events = POLLIN;
	stdin_poll.revents = 0;
	return (poll(&stdin_poll, 1, POLL_TIMEOUT_MS));
}
