package main

import "math"

const (
	FireworkDuration         = 3.0 // seconds of active real time
	FireworkParticlesPerSide = 28
	FireworkLeftOriginX      = 24.0
	FireworkRightOriginX     = 1000.0
	FireworkOriginY          = 744.0
	FireworkGravity          = 120.0
)

// FireworkPalette is the ordered 5-color grayscale palette from SPEC v2.
var FireworkPalette = [5][3]uint8{
	{0xFF, 0xFF, 0xFF}, // #FFFFFF
	{0xD9, 0xD9, 0xD9}, // #D9D9D9
	{0xB3, 0xB3, 0xB3}, // #B3B3B3
	{0x8C, 0x8C, 0x8C}, // #8C8C8C
	{0x66, 0x66, 0x66}, // #666666
}

type FireworkParticle struct {
	X, Y       float64
	ColorIndex int
}

func frac(z float64) float64 {
	return z - math.Floor(z)
}

// FireworkParticles computes the 28 left + 28 right particles for an event
// from generation epoch at t seconds after launch. Sources are the bottom
// corners (24,744) and (1000,744); both bursts fly upward and are mirrored
// horizontally.
func FireworkParticles(epoch int, t float64) []FireworkParticle {
	out := make([]FireworkParticle, 0, FireworkParticlesPerSide*2)
	t2 := t * t
	for i := 0; i < FireworkParticlesPerSide; i++ {
		u := float64(i) / float64(FireworkParticlesPerSide-1)
		theta := -2*math.Pi/3 + (math.Pi/3)*u
		s := 140 + 100*frac(float64(i)*0.6180339887+float64(epoch)*0.137)
		colorIdx := (i + epoch) % 5
		if colorIdx < 0 {
			colorIdx += 5
		}
		vx := s * math.Cos(theta)
		vy := s * math.Sin(theta)

		left := FireworkParticle{
			X:          FireworkLeftOriginX + vx*t,
			Y:          FireworkOriginY + vy*t + FireworkGravity*t2,
			ColorIndex: colorIdx,
		}
		right := FireworkParticle{
			X:          FireworkRightOriginX - vx*t,
			Y:          FireworkOriginY + vy*t + FireworkGravity*t2,
			ColorIndex: colorIdx,
		}
		out = append(out, left, right)
	}
	return out
}
