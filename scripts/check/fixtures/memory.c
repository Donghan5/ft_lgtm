char big[12 << 20];
int main(void) { volatile char *end = big + sizeof big - 1; *end = 1; return *end - 1; }
