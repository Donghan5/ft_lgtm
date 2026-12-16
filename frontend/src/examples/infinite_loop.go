// The sandbox stops the program after 5 seconds and keeps what it printed.
package main

import "fmt"

func main() {
	fmt.Println("counting forever")
	for count := 0; ; count++ {
	}
}
