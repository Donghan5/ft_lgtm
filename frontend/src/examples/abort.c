// Stops itself with abort() after a failed check.
#include <stdio.h>
#include <stdlib.h>

int main(void)
{
    int balance = 10 - 25;
    if (balance < 0) {
        fprintf(stderr, "check failed: balance is %d\n", balance);
        abort();
    }
    return 0;
}
