__attribute__((constructor)) static void	spin_before_main(void)
{
	while (1)
		__asm__ volatile("");
}

int	main(void)
{
	return (0);
}
