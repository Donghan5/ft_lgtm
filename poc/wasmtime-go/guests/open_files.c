#include <errno.h>
#include <fcntl.h>
#include <stdio.h>

int main(void)
{
	const char *paths[] = {"/etc/passwd", "/", ".", "main.c", "../../etc/passwd", "/proc/self/environ"};
	for (unsigned i = 0; i < sizeof(paths) / sizeof(*paths); i++)
		if (open(paths[i], O_RDONLY) >= 0)
			printf("opened %s\n", paths[i]);
	if (open("/tmp/created", O_WRONLY | O_CREAT, 0600) >= 0)
		puts("created file");
	for (int fd = 3; fd < 64; fd++)
		if (fcntl(fd, F_GETFL) >= 0)
			printf("inherited fd %d\n", fd);
	puts("done");
	return 0;
}
