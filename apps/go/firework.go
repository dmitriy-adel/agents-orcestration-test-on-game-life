package main

import "math"

const (
	FireworkDuration         = 3.0 // seconds of real time
	FireworkParticlesPerSide = 28
	FireworkLeftOriginX      = 24.0
	FireworkRightOriginX     = 1000.0
	FireworkOriginY          = 384.0
	FireworkGravity          = 120.0
)

// FireworkPalette is the ordered 7-color palette from SPEC.md section 5.
var FireworkPalette = [7][3]uint8{
	{0xFF, 0x3B, 0x30}, // #FF3B30
	{0xFF, 0xCC, 0x00}, // #FFCC00
	{0x34, 0xC7, 0x59}, // #34C759
	{0x00, 0xC7, 0xBE}, // #00C7BE
	{0x5A, 0xC8, 0xFA}, // #5AC8FA
	{0xAF, 0x52, 0xDE}, // #AF52DE
	{0xFF, 0x95, 0x00}, // #FF9500
}

type FireworkParticle struct {
	X, Y       float64
	ColorIndex int
}

func frac(z float64) float64 {
	return z - math.Floor(z)
}

// FireworkParticles computes the 28 left + 28 right particles for an event
// from generation epoch at t seconds after launch.
func FireworkParticles(epoch int, t float64) []FireworkParticle {
	out := make([]FireworkParticle, 0, FireworkParticlesPerSide*2)
	t2 := t * t
	for i := 0; i < FireworkParticlesPerSide; i++ {
		u := float64(i) / float64(FireworkParticlesPerSide-1)
		theta := -math.Pi/3 + (2*math.Pi/3)*u
		s := 140 + 100*frac(float64(i)*0.6180339887+float64(epoch)*0.137)
		colorIdx := (i + epoch) % 7
		if colorIdx < 0 {
			colorIdx += 7
		}

		// Left burst: direction theta.
		left := FireworkParticle{
			X:          FireworkLeftOriginX + s*math.Cos(theta)*t,
			Y:          FireworkOriginY + s*math.Sin(theta)*t + FireworkGravity*t2,
			ColorIndex: colorIdx,
		}
		// Right burst: direction theta + pi.
		rightAngle := theta + math.Pi
		right := FireworkParticle{
			X:          FireworkRightOriginX + s*math.Cos(rightAngle)*t,
			Y:          FireworkOriginY + s*math.Sin(rightAngle)*t + FireworkGravity*t2,
			ColorIndex: colorIdx,
		}
		out = append(out, left, right)
	}
	return out
}
