package channels

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GenerateWaveform64FromPCM16 computes WhatsApp's 64-byte waveform array (values 0..100)
// from signed 16-bit little-endian mono PCM bytes.
func GenerateWaveform64FromPCM16(pcm []byte) []byte {
	const numBars = 64
	waveform := make([]byte, numBars)
	totalSamples := len(pcm) / 2
	if totalSamples == 0 {
		return waveform
	}

	chunkSamples := totalSamples / numBars
	if chunkSamples < 1 {
		chunkSamples = 1
	}

	peaks := make([]float64, numBars)
	maxPeak := 0.0
	for i := 0; i < numBars; i++ {
		startSample := i * chunkSamples
		if startSample >= totalSamples {
			break
		}
		endSample := startSample + chunkSamples
		if endSample > totalSamples {
			endSample = totalSamples
		}
		localMax := 0.0
		for s := startSample; s < endSample; s++ {
			off := s * 2
			val := int16(binary.LittleEndian.Uint16(pcm[off : off+2]))
			absVal := math.Abs(float64(val)) / 32768.0
			if absVal > localMax {
				localMax = absVal
			}
		}
		peaks[i] = localMax
		if localMax > maxPeak {
			maxPeak = localMax
		}
	}

	if maxPeak > 0 {
		for i := 0; i < numBars; i++ {
			v := math.Round((peaks[i] / maxPeak) * 100.0)
			if v > 100 {
				v = 100
			}
			if v < 0 {
				v = 0
			}
			waveform[i] = byte(v)
		}
	}
	return waveform
}

func resolveFFmpegBinary() string {
	if exe, err := os.Executable(); err == nil {
		localFF := filepath.Join(filepath.Dir(exe), "ffmpeg.exe")
		if _, statErr := os.Stat(localFF); statErr == nil {
			return localFF
		}
		localUnix := filepath.Join(filepath.Dir(exe), "ffmpeg")
		if _, statErr := os.Stat(localUnix); statErr == nil {
			return localUnix
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil && strings.TrimSpace(p) != "" {
		return p
	}
	return ""
}

// EncodePCMToOggOpus converts mono 16-bit LE PCM audio into a WhatsApp-compatible
// OGG/Opus voice-note stream using ffmpeg (next to binary or in PATH).
func EncodePCMToOggOpus(pcm []byte, sampleRate int) (oggBytes []byte, durationSec uint32, waveform []byte, err error) {
	if len(pcm) < 2 {
		return nil, 0, nil, fmt.Errorf("empty PCM audio")
	}
	if sampleRate <= 0 {
		sampleRate = 24000
	}

	totalSamples := len(pcm) / 2
	sec := uint32(math.Round(float64(totalSamples) / float64(sampleRate)))
	if sec < 1 {
		sec = 1
	}
	waveform = GenerateWaveform64FromPCM16(pcm)

	ff := resolveFFmpegBinary()
	if ff == "" {
		return nil, 0, nil, fmt.Errorf("ffmpeg binary not found")
	}

	cmd := exec.Command(
		ff,
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-f", "s16le",
		"-ar", fmt.Sprintf("%d", sampleRate),
		"-ac", "1",
		"-i", "pipe:0",
		"-c:a", "libopus",
		"-ar", "48000",
		"-ac", "1",
		"-b:a", "32k",
		"-application", "voip",
		"-f", "ogg",
		"pipe:1",
	)
	cmd.Stdin = bytes.NewReader(pcm)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	if runErr := cmd.Run(); runErr != nil {
		return nil, 0, nil, fmt.Errorf("ffmpeg encode failed: %v (%s)", runErr, strings.TrimSpace(errBuf.String()))
	}
	if outBuf.Len() == 0 {
		return nil, 0, nil, fmt.Errorf("ffmpeg produced empty OGG output")
	}
	return outBuf.Bytes(), sec, waveform, nil
}
