package notify

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/calinrus-dev/semadesk/internal/kwin"
	"github.com/calinrus-dev/semadesk/internal/model"
)

func TestSynthesizeChimeWAVProducesValidPCM(t *testing.T) {
	for _, kind := range []string{"done", "waiting", "error", "info"} {
		wav := SynthesizeChimeWAV(kind)
		if len(wav) <= 44 {
			t.Fatalf("%s: wav too short (%d)", kind, len(wav))
		}
		if !bytes.Equal(wav[0:4], []byte("RIFF")) || !bytes.Equal(wav[8:12], []byte("WAVE")) {
			t.Fatalf("%s: invalid WAV header", kind)
		}
		dataLen := binary.LittleEndian.Uint32(wav[40:44])
		if int(dataLen) != len(wav)-44 {
			t.Fatalf("%s: data size mismatch: header=%d actual=%d", kind, dataLen, len(wav)-44)
		}
	}
}

func TestDispatchRespectsDisabledPreferences(t *testing.T) {
	n := New(kwin.HostEnv{BusAddress: "unix:path=/nonexistent/bus"}, model.Preferences{
		SoundEnabled:  false,
		NotifyEnabled: false,
		DNDFullscreen: false,
	})
	res := n.Dispatch(t.Context(), Event{Kind: "done", Title: "Finished"})
	if res.SoundPlayed || res.PopupSent {
		t.Fatalf("unexpected delivery when disabled: %+v", res)
	}
}
