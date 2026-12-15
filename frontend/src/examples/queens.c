// Recursive backtracking: counts every way to place N queens on an N x N board.
#include <stdio.h>

static unsigned place(unsigned all, unsigned columns, unsigned left, unsigned right)
{
    if (columns == all) {
        return 1;
    }
    unsigned solutions = 0;
    unsigned available = all & ~(columns | left | right);
    while (available != 0) {
        unsigned queen = available & -available;
        available ^= queen;
        solutions += place(all, columns | queen, (left | queen) << 1, (right | queen) >> 1);
    }
    return solutions;
}

int main(void)
{
    for (unsigned size = 4; size <= 11; size++) {
        printf("%2u queens: %u solutions\n", size, place((1u << size) - 1, 0, 0, 0));
    }
    return 0;
}
