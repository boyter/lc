// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"math"
)

type Concordance map[string]float64

func (con Concordance) magnitude() float64 {
	total := 0.0

	for _, v := range con {
		total = total + v*v
	}

	return math.Sqrt(total)
}

func BuildConcordance(words []string) Concordance {
	con := map[string]float64{}

	for _, key := range words {
		con[key] = con[key] + 1
	}

	return con
}

func Relation(con1 Concordance, con2 Concordance) float64 {
	return relation(con1, con1.magnitude(), con2, con2.magnitude())
}

// relation is Relation given both magnitudes already counted. A caller
// that compares one concordance against many holds the magnitudes of the
// ones it reuses instead of counting them again every time round; the
// product and the division are the same, so the answer is the same.
func relation(con1 Concordance, mag1 float64, con2 Concordance, mag2 float64) float64 {
	topValue := 0.0

	for name, count := range con1 {
		_, ok := con2[name]

		if ok {
			topValue = topValue + (count * con2[name])
		}
	}

	mag := mag1 * mag2

	if mag != 0 {
		return topValue / mag
	}

	return 0
}
