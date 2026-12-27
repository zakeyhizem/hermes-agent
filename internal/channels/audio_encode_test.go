package channels

import (
	"encoding/binary"
	"testing"
)

func TestGenerateWaveform64FromPCM16(t *testing.T) {
	// 128 samples of PCM16: first half quiet, second half peak amplitude
	pcm := make([]byte, 128*2)
	for i := 0; i < 64; i++ {
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(3200))
	}
	for i := 64; i < 128; i++ {
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(32767))
	}

	wave := GenerateWaveform64FromPCM16(pcm)
	if len(wave) != 64 {
		t.Fatalf("expected exactly 64 waveform bytes, got %d", len(wave))
	}
	for i, b := range wave {
		if b > 100 {
			t.Fatalf("waveform[%d] = %d exceeds max 100", i, b)
		}
	}
	if wave[0] >= wave[63] {
		t.Fatalf("expected later louder chunk (%d) > earlier quiet chunk (%d)", wave[63], wave[0])
	}

	emptyWave := GenerateWaveform64FromPCM16(nil)
	if len(emptyWave) != 64 {
		t.Fatalf("expected 64 zero bytes on empty PCM, got %d", len(emptyWave))
	}
}
