package youtube

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestScanDASHHeaders(t *testing.T) {
	mp4 := readFixture(t, "testdata/video.mp4.head")
	init, index, need, ok := ScanDASH(mp4)
	if !ok || need != 0 {
		t.Fatalf("mp4 ok=%v need=%d", ok, need)
	}
	if init != (ByteSpan{Start: 0, End: 741}) || index != (ByteSpan{Start: 742, End: 1229}) {
		t.Fatalf("mp4 ranges init=%+v index=%+v", init, index)
	}

	audio := readFixture(t, "testdata/audio.m4a.head")
	init, index, _, ok = ScanDASH(audio)
	if !ok || init != (ByteSpan{Start: 0, End: 722}) || index != (ByteSpan{Start: 723, End: 1018}) {
		t.Fatalf("audio ranges init=%+v index=%+v ok=%v", init, index, ok)
	}

	webm := readFixture(t, "testdata/video.webm.head")
	init, index, _, ok = ScanDASH(webm)
	if !ok || init != (ByteSpan{Start: 0, End: 220}) || index != (ByteSpan{Start: 221, End: 893}) {
		t.Fatalf("webm ranges init=%+v index=%+v ok=%v", init, index, ok)
	}
}

func TestScanDASHAsksForTheRestOfALargeMoov(t *testing.T) {
	payload := make([]byte, 100)
	moov := box("moov", payload)
	data := append(box("ftyp", []byte("isom")), moov...)
	_, _, need, ok := ScanDASH(data[:len(data)-10])
	if ok || need <= len(data) {
		t.Fatalf("ok=%v need=%d len=%d", ok, need, len(data))
	}
	data = append(data, box("sidx", []byte("index"))...)
	init, index, _, ok := ScanDASH(data)
	if !ok {
		t.Fatal("expected sidx")
	}
	if init.Start != 0 || index.End != int64(len(data)-1) || index.Start != init.End+1 {
		t.Fatalf("ranges init=%+v index=%+v len=%d", init, index, len(data))
	}
}

func box(kind string, payload []byte) []byte {
	buf := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(buf[:4], uint32(len(buf)))
	copy(buf[4:8], kind)
	copy(buf[8:], payload)
	return buf
}

func readFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
