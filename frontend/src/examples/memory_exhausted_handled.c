// Allocates until malloc returns NULL, then recovers and exits normally.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define BLOCK_BYTES (256 * 1024)
#define MAX_BLOCKS 64

int main(void)
{
    char *blocks[MAX_BLOCKS];
    int count = 0;
    while (count < MAX_BLOCKS && (blocks[count] = malloc(BLOCK_BYTES)) != NULL) {
        memset(blocks[count], count + 1, BLOCK_BYTES);
        count++;
    }
    int intact = 0;
    for (int i = 0; i < count; i++) {
        intact += blocks[i][BLOCK_BYTES - 1] == i + 1;
        free(blocks[i]);
    }
    printf("malloc refused block %d of %d KiB\n", count + 1, BLOCK_BYTES / 1024);
    printf("%s\n", count < MAX_BLOCKS && intact == count ? "every block was intact" : "unexpected result");
    return 0;
}
