package main

import (
	"math"
	"testing"

	"pgregory.net/rapid"
)

// genFTMSPayload generates FTMS Treadmill Data payload with given speed.
// Format: [flags(1), status(1), speed_low(1), speed_high(1), ...remaining(10)]
func genFTMSPayload(t *rapid.T) ([]byte, float64) {
	speed := rapid.Float64Range(0, 2).Draw(t, "speed")
	speedBytes := encodeSpeedCommand(speed)[1:] // Extract bytes only

	// Standard FTMS format matching real device
	payload := []byte{0x84, 0x04}
	payload = append(payload, speedBytes...)
	payload = append(payload, 0x7d, 0x0c, 0x00, 0x17, 0x01, 0xff, 0xff, 0xff, 0x70, 0x21)

	return payload, speed
}

// TestProperty_EncodeSpeedCommand_RoundTrip validates binary codec round-trip property:
// ∀ mph ∈ [0, 2], decodeTreadmillSpeed(encodeSpeedCommand(mph)[1:3]) ≈ mph
func TestProperty_EncodeSpeedCommand_RoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		mph := rapid.Float64Range(0, 2).Draw(t, "mph")

		encoded := encodeSpeedCommand(mph)
		decoded, err := decodeTreadmillSpeed(encoded[1:])
		if err != nil {
			t.Fatalf("decode error: %v", err)
		}
		if math.Abs(decoded-mph) > 0.01 {
			t.Fatalf("round-trip failed: mph=%f, decoded=%f, delta=%f", mph, decoded, math.Abs(decoded-mph))
		}
	})
}

// TestProperty_DecodeFTMSPayload_RoundTrip validates FTMS payload extraction:
// Speed extracted from constructed payload matches original speed
func TestProperty_DecodeFTMSPayload_RoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		payload, originalSpeed := genFTMSPayload(t)

		decoded, err := decodeFTMSPayload(payload)
		if err != nil {
			t.Fatalf("decode error: %v", err)
		}
		if math.Abs(decoded-originalSpeed) > 0.01 {
			t.Fatalf("round-trip failed: original=%f, decoded=%f, delta=%f", originalSpeed, decoded, math.Abs(decoded-originalSpeed))
		}
	})
}

// TestProperty_SpeedSelection_DomainConstraints validates speed functions produce valid speeds for each level
func TestProperty_SpeedSelection_DomainConstraints(t *testing.T) {
	// Valid speeds for each level
	levelValidSpeeds := map[int]map[float64]bool{
		1: {0.6: true, 0.8: true},
		2: {0.6: true, 0.8: true, 1.0: true},
		3: {0.8: true, 1.0: true, 1.2: true},
		4: {1.0: true, 1.2: true, 1.4: true},
		5: {1.2: true, 1.4: true, 1.6: true},
		6: {1.4: true, 1.6: true, 1.8: true},
		7: {1.6: true, 1.8: true},
	}

	markovValidSpeeds := map[float64]bool{0.6: true, 0.8: true, 1.0: true}

	rapid.Check(t, func(t *rapid.T) {
		current := rapid.SampledFrom([]float64{0.6, 0.8, 1.0}).Draw(t, "current")
		level := rapid.IntRange(1, 7).Draw(t, "level")

		// Test Markov chain
		markovNext := nextSpeedMarkov(current)
		if !markovValidSpeeds[markovNext] {
			t.Fatalf("nextSpeedMarkov(%f) = %f, not in valid set {0.6, 0.8, 1.0}", current, markovNext)
		}

		// Test intensity level selection - speed output depends on level, not input
		levelNext := nextSpeedByIntensity(current, level)
		validSpeeds := levelValidSpeeds[level]
		if !validSpeeds[levelNext] {
			t.Fatalf("nextSpeedByIntensity(%f, %d) = %f, not in valid set for level %d", current, level, levelNext, level)
		}
	})
}

// TestProperty_Markov_TransitionValidity validates no invalid transitions (max ±0.2 mph jumps)
func TestProperty_Markov_TransitionValidity(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		current := rapid.SampledFrom([]float64{0.6, 0.8, 1.0}).Draw(t, "current")

		next := nextSpeedMarkov(current)
		delta := math.Abs(next - current)

		// Allow up to 0.2 mph transitions (accounting for floating point precision)
		if delta > 0.201 {
			t.Fatalf("invalid transition: %f -> %f (delta=%f exceeds 0.2)", current, next, delta)
		}
	})
}

// TestProperty_SpeedForIntensityChange_Deterministic validates deterministic
// speed selection for each intensity level.
func TestProperty_SpeedForIntensityChange_Deterministic(t *testing.T) {
	valid := map[float64]bool{
		0.6: true,
		0.8: true,
		1.0: true,
		1.2: true,
		1.4: true,
		1.6: true,
		1.8: true,
	}

	rapid.Check(t, func(t *rapid.T) {
		level := rapid.IntRange(-5, 12).Draw(t, "level")

		chosen1 := speedForIntensityChange(level)
		chosen2 := speedForIntensityChange(level)

		if !valid[chosen1] {
			t.Fatalf("speedForIntensityChange(%d) = %f not in valid deterministic set", level, chosen1)
		}
		if chosen1 != chosen2 {
			t.Fatalf("speedForIntensityChange(%d) not deterministic: %f then %f", level, chosen1, chosen2)
		}
	})
}
