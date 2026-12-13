package youtube

import "encoding/binary"

const (
	ebmlID    = 0x1A45DFA3
	segmentID = 0x18538067
	cuesID    = 0x1C53BB6B
)

// ScanDASH reads an ISO BMFF or WebM header and returns the initialization
// and index byte ranges a DASH SegmentBase manifest needs.
// need is how many prefix bytes are required when the header is incomplete.
func ScanDASH(data []byte) (init ByteSpan, index ByteSpan, need int, ok bool) {
	if len(data) >= 8 && string(data[4:8]) == "ftyp" {
		return scanMP4(data)
	}
	if len(data) >= 4 && binary.BigEndian.Uint32(data[:4]) == ebmlID {
		return scanWebM(data)
	}
	if len(data) < 8 {
		return ByteSpan{}, ByteSpan{}, 8, false
	}
	return ByteSpan{}, ByteSpan{}, 0, false
}

func scanMP4(data []byte) (ByteSpan, ByteSpan, int, bool) {
	offset := 0
	sawMoov := false
	for offset < len(data) {
		if len(data)-offset < 8 {
			return ByteSpan{}, ByteSpan{}, offset + 8, false
		}
		size32 := binary.BigEndian.Uint32(data[offset : offset+4])
		kind := string(data[offset+4 : offset+8])
		header := 8
		var boxSize int64
		switch size32 {
		case 0:
			return ByteSpan{}, ByteSpan{}, 0, false
		case 1:
			if len(data)-offset < 16 {
				return ByteSpan{}, ByteSpan{}, offset + 16, false
			}
			boxSize = int64(binary.BigEndian.Uint64(data[offset+8 : offset+16]))
			header = 16
		default:
			boxSize = int64(size32)
		}
		if boxSize < int64(header) {
			return ByteSpan{}, ByteSpan{}, 0, false
		}
		if kind == "sidx" {
			if !sawMoov {
				return ByteSpan{}, ByteSpan{}, 0, false
			}
			start := int64(offset)
			return ByteSpan{Start: 0, End: start - 1}, ByteSpan{Start: start, End: start + boxSize - 1}, 0, true
		}
		if kind == "moov" {
			sawMoov = true
		}
		next := int64(offset) + boxSize
		if next > int64(len(data)) {
			return ByteSpan{}, ByteSpan{}, int(next) + 16, false
		}
		offset = int(next)
	}
	return ByteSpan{}, ByteSpan{}, offset + 8, false
}

func scanWebM(data []byte) (ByteSpan, ByteSpan, int, bool) {
	offset := 0
	for offset < len(data) {
		id, idLen, size, sizeLen, complete, need := readElement(data, offset)
		if !complete {
			return ByteSpan{}, ByteSpan{}, need, false
		}
		payload := offset + idLen + sizeLen
		if id == segmentID {
			return scanSegment(data, payload)
		}
		if size < 0 {
			return ByteSpan{}, ByteSpan{}, 0, false
		}
		next := int64(payload) + size
		if next > int64(len(data)) {
			return ByteSpan{}, ByteSpan{}, int(next) + 8, false
		}
		offset = int(next)
	}
	return ByteSpan{}, ByteSpan{}, offset + 8, false
}

func scanSegment(data []byte, offset int) (ByteSpan, ByteSpan, int, bool) {
	for offset < len(data) {
		id, idLen, size, sizeLen, complete, need := readElement(data, offset)
		if !complete {
			return ByteSpan{}, ByteSpan{}, need, false
		}
		if id == cuesID {
			if size < 0 {
				return ByteSpan{}, ByteSpan{}, 0, false
			}
			header := int64(idLen + sizeLen)
			return ByteSpan{Start: 0, End: int64(offset) - 1}, ByteSpan{Start: int64(offset), End: int64(offset) + header + size - 1}, 0, true
		}
		if size < 0 {
			return ByteSpan{}, ByteSpan{}, 0, false
		}
		next := int64(offset+idLen+sizeLen) + size
		if next > int64(len(data)) {
			return ByteSpan{}, ByteSpan{}, int(next) + 12, false
		}
		offset = int(next)
	}
	return ByteSpan{}, ByteSpan{}, offset + 12, false
}

func readElement(data []byte, offset int) (id uint64, idLen int, size int64, sizeLen int, complete bool, need int) {
	if offset >= len(data) {
		return 0, 0, 0, 0, false, offset + 8
	}
	var ok bool
	id, idLen, ok = readID(data, offset)
	if !ok {
		return 0, 0, 0, 0, false, offset + 8
	}
	var unknown bool
	size, sizeLen, unknown, ok = readVint(data, offset+idLen)
	if !ok {
		return 0, 0, 0, 0, false, offset + idLen + 8
	}
	if unknown {
		size = -1
	}
	return id, idLen, size, sizeLen, true, 0
}

func readID(data []byte, offset int) (uint64, int, bool) {
	if offset >= len(data) {
		return 0, 0, false
	}
	first := data[offset]
	length := 1
	mask := byte(0x80)
	for length <= 4 && first&mask == 0 {
		mask >>= 1
		length++
	}
	if length > 4 || offset+length > len(data) {
		return 0, length, false
	}
	var value uint64
	for i := 0; i < length; i++ {
		value = (value << 8) | uint64(data[offset+i])
	}
	return value, length, true
}

func readVint(data []byte, offset int) (int64, int, bool, bool) {
	if offset >= len(data) {
		return 0, 0, false, false
	}
	first := data[offset]
	length := 1
	mask := byte(0x80)
	for length <= 8 && first&mask == 0 {
		mask >>= 1
		length++
	}
	if length > 8 || offset+length > len(data) {
		return 0, length, false, false
	}
	value := int64(first) & ((1 << (8 - length)) - 1)
	for i := 1; i < length; i++ {
		value = (value << 8) | int64(data[offset+i])
	}
	unknown := value == (int64(1)<<(7*length))-1
	return value, length, unknown, true
}
