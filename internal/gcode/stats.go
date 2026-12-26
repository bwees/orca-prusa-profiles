package gcode

import "math"

const (
	roundedEdgeFraction = 1 - math.Pi/4
	singleEvent         = 1
)

type extrusion struct {
	path, filament, width, height, speed, acceleration, fan float64
}

func (p Phase) extrude(feature Feature, e extrusion) {
	for _, view := range feature.views() {
		stats := p.Features[view]
		stats.add(e)
		p.Features[view] = stats
	}
}

func (s *FeatureStats) add(e extrusion) {
	s.PathMM += e.path
	s.FilamentMM += e.filament
	s.Speed.add(e.speed, e.path)
	s.Acceleration.add(e.acceleration, e.path)
	s.FanPercent.add(e.fan, e.path)
	if e.width > 0 && e.height > 0 {
		s.DeclaredWidthMM.add(e.width, e.path)
		s.filamentPerHeight += e.filament / e.height
		s.heightPath += e.path * e.height
	}
}

func (p Phase) measureWidths(diameter float64) {
	filamentArea := math.Pi * diameter * diameter / 4
	for feature, stats := range p.Features {
		if measured := stats.DeclaredWidthMM.Weight(); measured > 0 {
			stats.WidthMM = (filamentArea*stats.filamentPerHeight + roundedEdgeFraction*stats.heightPath) / measured
			p.Features[feature] = stats
		}
	}
}

func (s *RetractionStats) add(r retraction, deretract move, z float64) {
	s.Count++
	s.LengthMM.add(r.length, singleEvent)
	s.Speed.add(r.speed, singleEvent)
	s.DeretractLengthMM.add(deretract.filament, singleEvent)
	s.DeretractSpeed.add(deretract.speed, singleEvent)
	s.LiftMM.add(r.peakZ-max(r.startZ, z), singleEvent)
}
