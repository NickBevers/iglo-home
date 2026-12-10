// Command iglo-home is the TV app of Iglo-OS. See docs/plan.md; nothing runs
// yet.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "iglo-home: not built yet, see docs/plan.md")
	os.Exit(1)
}
