// Tries to read from a socket: the sandbox has no network, so the build is rejected.
#include <stdio.h>
#include <sys/socket.h>

int main(void)
{
    char buffer[128];
    ssize_t received = recv(3, buffer, sizeof buffer, 0);
    printf("received %zd bytes\n", received);
    return 0;
}
