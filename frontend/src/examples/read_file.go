// The sandbox has no filesystem: the program is refused before it runs.
package main

import (
	"fmt"
	"os"
)

func main() {
	text, err := os.ReadFile("/etc/passwd")
	fmt.Println(string(text), err)
}
