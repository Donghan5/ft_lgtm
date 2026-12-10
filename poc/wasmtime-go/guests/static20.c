#define ARRAY_SIZE 20971520

static char	g_bytes[ARRAY_SIZE];

int	main(int argc, char **argv)
{
	(void)argv;
	g_bytes[argc] = 1;
	return (g_bytes[argc + 1]);
}
