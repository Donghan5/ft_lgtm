#include <dirent.h>

int	main(void)
{
	DIR	*directory;

	directory = opendir("/");
	return (directory && readdir(directory));
}
