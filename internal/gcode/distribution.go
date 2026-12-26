package gcode

import (
	"cmp"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strconv"
)

const (
	maxDominantValues = 5
	dominantDigits    = 3
	valuesPerUnit     = 1e6
)

type Distribution map[float64]float64

type Share struct {
	Value float64 `json:"value"`
	Share float64 `json:"share"`
}

func (d *Distribution) add(value, weight float64) {
	if *d == nil {
		*d = Distribution{}
	}
	(*d)[math.Round(value*valuesPerUnit)/valuesPerUnit] += weight
}

func (d Distribution) Weight() float64 {
	var total float64
	for _, weight := range d {
		total += weight
	}
	return total
}

func (d Distribution) Mean() float64 {
	if len(d) == 0 {
		return 0
	}
	var sum float64
	for value, weight := range d {
		sum += value * weight
	}
	return sum / d.Weight()
}

func (d Distribution) Min() float64 {
	if len(d) == 0 {
		return 0
	}
	return slices.Min(slices.Collect(maps.Keys(d)))
}

func (d Distribution) Max() float64 {
	if len(d) == 0 {
		return 0
	}
	return slices.Max(slices.Collect(maps.Keys(d)))
}

func (d Distribution) Main() float64 {
	if len(d) == 0 {
		return 0
	}
	return d.Dominant()[0].Value
}

func (d Distribution) Dominant() []Share {
	bins, total := map[float64]float64{}, d.Weight()
	for value, weight := range d {
		bins[roundDigits(value)] += weight / total
	}
	shares := make([]Share, 0, len(bins))
	for value, share := range bins {
		shares = append(shares, Share{Value: value, Share: share})
	}
	slices.SortFunc(shares, func(a, b Share) int {
		return cmp.Or(cmp.Compare(b.Share, a.Share), cmp.Compare(a.Value, b.Value))
	})
	return shares[:min(len(shares), maxDominantValues)]
}

func (d Distribution) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Mean     float64 `json:"mean"`
		Min      float64 `json:"min"`
		Max      float64 `json:"max"`
		Dominant []Share `json:"dominant"`
	}{d.Mean(), d.Min(), d.Max(), d.Dominant()})
}

func roundDigits(value float64) float64 {
	return parseNumber(strconv.FormatFloat(value, 'g', dominantDigits, 64))
}
