/* The nine parameters are fixed by the WASI path_open ABI. */
__attribute__((import_module("wasi_snapshot_preview1"),
		import_name("path_open")))
int	path_open(int dir_fd, int dir_flags, int path, int path_length,
		int open_flags, long long rights_base, long long rights_inheriting,
		int fd_flags, int opened_fd);

int	main(void)
{
	return (path_open(3, 0, 0, 0, 0, 0, 0, 0, 0));
}
