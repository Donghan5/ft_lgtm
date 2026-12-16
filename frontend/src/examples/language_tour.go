// Structs, interfaces, sorting, maps, goroutines and channels.
package main

import (
	"fmt"
	"sort"
	"sync"
)

type Planet struct {
	Name string
	Mass float64
}

func (p Planet) String() string {
	return fmt.Sprintf("%-8s %7.2f", p.Name, p.Mass)
}

func printSorted(planets []Planet, title string, less func(a, b Planet) bool) {
	sorted := append([]Planet(nil), planets...)
	sort.Slice(sorted, func(i, j int) bool { return less(sorted[i], sorted[j]) })
	fmt.Println(title)
	for _, planet := range sorted {
		fmt.Printf("  %v\n", planet)
	}
}

func totalMass(planets []Planet) float64 {
	masses := make(chan float64)
	var workers sync.WaitGroup
	for _, planet := range planets {
		workers.Add(1)
		go func() {
			defer workers.Done()
			masses <- planet.Mass
		}()
	}
	go func() {
		workers.Wait()
		close(masses)
	}()
	total := 0.0
	for mass := range masses {
		total += mass
	}
	return total
}

func main() {
	planets := []Planet{
		{"Mercury", 0.06}, {"Venus", 0.82}, {"Earth", 1.00}, {"Mars", 0.11},
		{"Jupiter", 317.8}, {"Saturn", 95.2}, {"Uranus", 14.5}, {"Neptune", 17.1},
	}

	fmt.Print("hello, world\n\n")
	printSorted(planets, "Planets by name", func(a, b Planet) bool { return a.Name < b.Name })
	printSorted(planets, "Planets by mass (Earth = 1)", func(a, b Planet) bool { return a.Mass < b.Mass })
	fmt.Printf("All planets, summed by %d goroutines: %.2f\n", len(planets), totalMass(planets))
}
