#include <sys/socket.h>
int main(void) { char byte; return (int)recv(0, &byte, 1, 0); }
