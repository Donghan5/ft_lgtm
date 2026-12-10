int	main(void)
{
	volatile int	*address;

	address = (volatile int *)0xFFFFFF00;
	return (*address);
}
