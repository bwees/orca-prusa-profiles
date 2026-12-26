package gcode

import (
	"math"
	"strings"
)

const (
	axisX = iota
	axisY
	axisZ
	axisE
	axisCount
)

const axisLetters = "XYZE"

const (
	codeRapidMove        = "G0"
	codeMove             = "G1"
	codeClockwiseArc     = "G2"
	codeCounterArc       = "G3"
	codeHome             = "G28"
	codeAbsolute         = "G90"
	codeRelative         = "G91"
	codeSetPosition      = "G92"
	codeAbsoluteFilament = "M82"
	codeRelativeFilament = "M83"
	codeFanOn            = "M106"
	codeFanOff           = "M107"
	codeAcceleration     = "M204"
	codeProgress         = "M73"
	toolPrefix           = "T"
)

type machine struct {
	position            [axisCount]float64
	relative, relativeE bool
	speed               float64
	printAcceleration   float64
	travelAcceleration  float64
	tool                int
	filaments           map[int]*filament
}

type filament struct {
	position, peak float64
	retraction     *retraction
}

type retraction struct {
	length, speed, startZ, peakZ float64
}

type move struct {
	path, planar, filament, speed float64
}

func newMachine() machine {
	return machine{filaments: map[int]*filament{}}
}

func (m move) extrudes() bool { return m.filament > 0 && m.planar > 0 }
func (m move) travels() bool  { return m.filament == 0 && m.planar > 0 }

func (m *machine) filament() *filament {
	current, ok := m.filaments[m.tool]
	if !ok {
		current = &filament{}
		m.filaments[m.tool] = current
	}
	return current
}

func (f *filament) advance(length float64) {
	f.position += length
	f.peak = max(f.peak, f.position)
}

func (f *filament) retract(m move, z float64) {
	if f.retraction == nil {
		f.retraction = &retraction{speed: m.speed, startZ: z, peakZ: z}
	}
	f.retraction.length -= m.filament
}

func (m *machine) move(code string, args words) move {
	m.speed = args.or('F', m.speed*secondsPerMinute) / secondsPerMinute
	if m.relativeE {
		m.position[axisE] = 0
	}
	start, target := m.position, m.target(args)
	m.position = target
	planar := math.Hypot(target[axisX]-start[axisX], target[axisY]-start[axisY])
	if code == codeClockwiseArc || code == codeCounterArc {
		planar = arcLength(start, target, args, code == codeClockwiseArc)
	}
	return move{
		path:     math.Hypot(planar, target[axisZ]-start[axisZ]),
		planar:   planar,
		filament: target[axisE] - start[axisE],
		speed:    m.speed,
	}
}

func (m *machine) target(args words) [axisCount]float64 {
	target := m.position
	for axis := range target {
		value, given := args[axisLetters[axis]]
		switch relative := m.relative && axis != axisE || m.relativeE && axis == axisE; {
		case given && relative:
			target[axis] += value
		case given:
			target[axis] = value
		}
	}
	return target
}

func arcLength(start, target [axisCount]float64, args words, clockwise bool) float64 {
	dx, dy := target[axisX]-start[axisX], target[axisY]-start[axisY]
	if radius, ok := args['R']; ok {
		minor := 2 * math.Asin(min(1, math.Hypot(dx, dy)/2/math.Abs(radius)))
		if radius < 0 {
			minor = 2*math.Pi - minor
		}
		return minor * math.Abs(radius)
	}
	i, j := args['I'], args['J']
	sweep := math.Atan2(dy-j, dx-i) - math.Atan2(-j, -i)
	if clockwise {
		sweep = -sweep
	}
	if sweep <= 0 {
		sweep += 2 * math.Pi
	}
	return sweep * math.Hypot(i, j)
}

func (m *machine) configure(code string, args words) {
	switch code {
	case codeHome:
		m.position[axisX], m.position[axisY], m.position[axisZ] = 0, 0, 0
	case codeAbsolute, codeRelative:
		m.relative = code == codeRelative
	case codeAbsoluteFilament, codeRelativeFilament:
		m.relativeE = code == codeRelativeFilament
	case codeSetPosition:
		for axis := range m.position {
			m.position[axis] = args.or(axisLetters[axis], m.position[axis])
		}
	case codeAcceleration:
		m.printAcceleration = args.or('P', args.or('S', m.printAcceleration))
		m.travelAcceleration = args.or('T', args.or('S', m.travelAcceleration))
	}
}

func setsPosition(line string) bool {
	code, rest, _ := strings.Cut(line, " ")
	args := parseWords(strings.Fields(rest))
	switch code {
	case codeRapidMove, codeMove, codeClockwiseArc, codeCounterArc, codeSetPosition:
		return args.has('X', 'Y', 'Z') || !args.has('E')
	}
	return false
}
