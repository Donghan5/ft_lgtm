#include <stdio.h>
#include <sys/socket.h>

int main(void)
{
	char byte = 0;
	for (int fd = 0; fd < 64; fd++) {
		if (recv(fd, &byte, 1, 0) >= 0)
			printf("received on %d\n", fd);
		if (send(fd, &byte, 1, 0) >= 0)
			printf("sent on %d\n", fd);
	}
	puts("done");
	return 0;
}
