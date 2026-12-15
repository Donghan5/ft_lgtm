// Uses 8 MB of the 10 MB memory limit: a prime sieve with one byte per number.
#include <stdio.h>

#define LIMIT 8000000

static unsigned char composite[LIMIT];

int main(void)
{
    unsigned primes = 0;
    for (unsigned n = 2; n < LIMIT; n++) {
        if (composite[n]) {
            continue;
        }
        primes++;
        for (unsigned long long multiple = (unsigned long long)n * n; multiple < LIMIT; multiple += n) {
            composite[multiple] = 1;
        }
    }
    printf("%u primes below %d\n", primes, LIMIT);
    return 0;
}
