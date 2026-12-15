// Structs, function pointers, sorting, strings and heap memory.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    char name[16];
    double mass;
} Planet;

typedef int (*Comparison)(const void *, const void *);

static int by_name(const void *a, const void *b)
{
    return strcmp(((const Planet *)a)->name, ((const Planet *)b)->name);
}

static int by_mass(const void *a, const void *b)
{
    double left = ((const Planet *)a)->mass;
    double right = ((const Planet *)b)->mass;
    return (left > right) - (left < right);
}

static void print_sorted(const Planet *planets, size_t count, const char *title, Comparison compare)
{
    Planet *sorted = malloc(count * sizeof *sorted);
    if (sorted == NULL) {
        fprintf(stderr, "out of memory\n");
        exit(1);
    }
    memcpy(sorted, planets, count * sizeof *sorted);
    qsort(sorted, count, sizeof *sorted, compare);
    printf("%s\n", title);
    for (size_t i = 0; i < count; i++) {
        printf("  %-8s %7.2f\n", sorted[i].name, sorted[i].mass);
    }
    free(sorted);
}

int main(void)
{
    const Planet planets[] = {
        {"Mercury", 0.06}, {"Venus", 0.82}, {"Earth", 1.00}, {"Mars", 0.11},
        {"Jupiter", 317.8}, {"Saturn", 95.2}, {"Uranus", 14.5}, {"Neptune", 17.1},
    };
    const size_t count = sizeof planets / sizeof planets[0];

    printf("hello, world\n\n");
    print_sorted(planets, count, "Planets by name", by_name);
    print_sorted(planets, count, "Planets by mass (Earth = 1)", by_mass);
    return 0;
}
