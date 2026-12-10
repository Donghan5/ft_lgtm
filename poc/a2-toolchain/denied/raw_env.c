__attribute__((import_module("env"), import_name("host_call")))
int	host_call(void);

int	main(void)
{
	return (host_call());
}
