// Command gensounds writes the app's four sounds: short, quiet sine tones at 22 kHz mono.
package main

import (
	"bytes"
	"encoding/binary"
	"log"
	"math"
	"os"
	"path/filepath"
)

const rate = 22050

type note struct {
	hz, seconds, volume float64 // hz 0 is silence
}

func samples(notes []note) []int16 {
	var out []int16
	for _, n := range notes {
		count := int(n.seconds * rate)
		for i := range count {
			t := float64(i) / rate
			// a 5 ms fade in and a decaying tail, so nothing clicks
			env := math.Min(1, t/0.005) * math.Pow(1-float64(i)/float64(count), 1.6)
			v := 0.0
			if n.hz > 0 {
				v = math.Sin(2*math.Pi*n.hz*t) + 0.2*math.Sin(4*math.Pi*n.hz*t)
			}
			out = append(out, int16(v*env*n.volume*32767/1.2))
		}
	}
	return out
}

func wav(s []int16) []byte {
	var b bytes.Buffer
	data := uint32(len(s) * 2)
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, 36+data)
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, data)
	binary.Write(&b, binary.LittleEndian, s)
	return b.Bytes()
}

func main() {
	dir := filepath.Join("internal", "notify", "sounds")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Fatal(err)
	}
	for name, notes := range map[string][]note{
		"sent":     {{880, 0.12, 0.25}, {1318.5, 0.22, 0.25}},
		"practice": {{659.3, 0.30, 0.18}},
		"held":     {{1200, 0.05, 0.12}},
		"error":    {{196, 0.13, 0.28}, {0, 0.06, 0}, {196, 0.18, 0.28}},
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".wav"), wav(samples(notes)), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
