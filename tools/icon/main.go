package main

import (
	"fmt"
	"os"

	"myclash/internal/desktop"
)

func main() {
	if err := os.MkdirAll("build/AppIcon.iconset", 0755); err != nil {
		panic(err)
	}
	for _, size := range []int{16, 32, 128, 256, 512} {
		for scale, suffix := range []string{"", "@2x"} {
			name := fmt.Sprintf("build/AppIcon.iconset/icon_%dx%d%s.png", size, size, suffix)
			if err := os.WriteFile(name, desktop.Icon(size*(scale+1), false), 0644); err != nil {
				panic(err)
			}
		}
	}
}
