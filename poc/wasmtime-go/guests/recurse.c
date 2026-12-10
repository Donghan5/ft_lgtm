static int	recurse(volatile int depth)
{
	return (recurse(depth + 1) + depth);
}

int	main(void)
{
	return (recurse(0));
}
