// Command land converts Natural Earth 110m land polygons to an offline dot mask.
// curl -fsSL https://raw.githubusercontent.com/nvkelso/natural-earth-vector/master/geojson/ne_110m_land.geojson | go run ./tools/land >internal/desktop/land.txt
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	var collection struct {
		Features []struct {
			Geometry struct{ Coordinates [][][2]float64 }
		}
	}
	if e := json.NewDecoder(os.Stdin).Decode(&collection); e != nil {
		panic(e)
	}
	for j := 0; j < 68; j++ {
		for i := 0; i < 180; i++ {
			x, y := float64(i)*2-179, 80-float64(j)*2
			land := false
			for _, f := range collection.Features {
				for _, points := range f.Geometry.Coordinates {
					a := points[len(points)-1]
					for _, b := range points {
						if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
							land = !land
						}
						a = b
					}
				}
			}
			if land {
				fmt.Print("o")
			} else {
				fmt.Print(".")
			}
		}
		fmt.Println()
	}
}
