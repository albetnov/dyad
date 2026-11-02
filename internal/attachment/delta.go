package attachment

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// This file implements the delta format used by revision chains. A delta is a
// sequence of line-level copy and insert operations over its base revision.
// The format is private to Dyad: it is written by buildDelta and only read by
// applyDelta. Every delta is applied and compared against the new bytes before
// it is stored, so a codec bug degrades to a full copy instead of corrupting a
// revision.

var deltaMagic = []byte("DYD1")

const (
	deltaOpCopy   byte = 0
	deltaOpInsert byte = 1

	// maxCopyCandidates bounds the base-line candidates considered per match so
	// a file with many repeated lines cannot make matching quadratic.
	maxCopyCandidates = 8
	// minCopyRun keeps single-line copies out of the stream; they cost more as
	// a copy operation than as an insert.
	minCopyRun = 2
)

// deltaOps is one decoded operation: copy count lines starting at start, or
// insert data verbatim.
type deltaOp struct {
	kind  byte
	start int
	count int
	data  []byte
}

// buildDelta returns a copy/insert delta that turns base into target. It
// returns an error when the produced delta does not reproduce target, which
// tells the caller to store a full copy instead.
func buildDelta(base, target []byte) ([]byte, error) {
	baseLines := splitLines(base)
	targetLines := splitLines(target)

	index := make(map[uint64][]int, len(baseLines))
	for position, line := range baseLines {
		hash := lineHash(line)
		if len(index[hash]) < maxCopyCandidates {
			index[hash] = append(index[hash], position)
		}
	}

	ops := make([]deltaOp, 0, 16)
	for position := 0; position < len(targetLines); {
		if start, length := longestRun(baseLines, targetLines, index, position); length >= minCopyRun {
			ops = append(ops, deltaOp{kind: deltaOpCopy, start: start, count: length})
			position += length
			continue
		}

		insertStart := position
		position++
		for position < len(targetLines) {
			if _, length := longestRun(baseLines, targetLines, index, position); length >= minCopyRun {
				break
			}
			position++
		}
		ops = append(ops, deltaOp{kind: deltaOpInsert, data: joinLines(targetLines[insertStart:position])})
	}

	encoded := encodeDelta(ops)
	rebuilt, err := applyDelta(base, encoded)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(rebuilt, target) {
		return nil, errors.New("attachment delta: reconstructed content does not match")
	}
	return encoded, nil
}

// applyDelta reconstructs a revision from its base content and delta stream.
func applyDelta(base, delta []byte) ([]byte, error) {
	ops, err := decodeDelta(delta)
	if err != nil {
		return nil, err
	}
	lines := splitLines(base)

	var out bytes.Buffer
	out.Grow(len(base))
	for position, op := range ops {
		switch op.kind {
		case deltaOpCopy:
			if op.start < 0 || op.count < 0 || op.start+op.count > len(lines) {
				return nil, fmt.Errorf("attachment delta: copy operation %d is out of range", position)
			}
			for _, line := range lines[op.start : op.start+op.count] {
				out.Write(line)
			}
		case deltaOpInsert:
			out.Write(op.data)
		default:
			return nil, fmt.Errorf("attachment delta: unknown operation %d", op.kind)
		}
	}
	return out.Bytes(), nil
}

// compressDelta gzips an encoded delta for storage.
func compressDelta(delta []byte) ([]byte, error) {
	var out bytes.Buffer
	writer := gzip.NewWriter(&out)
	if _, err := writer.Write(delta); err != nil {
		return nil, fmt.Errorf("compress attachment delta: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("compress attachment delta: %w", err)
	}
	return out.Bytes(), nil
}

// decompressDelta reverses compressDelta and bounds the inflated size so a
// corrupt or hostile payload cannot exhaust memory.
func decompressDelta(payload []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("decompress attachment delta: %w", err)
	}
	defer reader.Close()

	delta, err := io.ReadAll(io.LimitReader(reader, int64(maxDeltaBytes)))
	if err != nil {
		return nil, fmt.Errorf("decompress attachment delta: %w", err)
	}
	return delta, nil
}

func longestRun(baseLines, targetLines [][]byte, index map[uint64][]int, targetStart int) (start, length int) {
	for _, candidate := range index[lineHash(targetLines[targetStart])] {
		if !bytes.Equal(baseLines[candidate], targetLines[targetStart]) {
			continue
		}
		run := 1
		for candidate+run < len(baseLines) &&
			targetStart+run < len(targetLines) &&
			bytes.Equal(baseLines[candidate+run], targetLines[targetStart+run]) {
			run++
		}
		if run > length {
			start, length = candidate, run
		}
	}
	return start, length
}

func encodeDelta(ops []deltaOp) []byte {
	var out bytes.Buffer
	out.Write(deltaMagic)
	writeUvarint(&out, uint64(len(ops)))
	for _, op := range ops {
		out.WriteByte(op.kind)
		switch op.kind {
		case deltaOpCopy:
			writeUvarint(&out, uint64(op.start))
			writeUvarint(&out, uint64(op.count))
		case deltaOpInsert:
			writeUvarint(&out, uint64(len(op.data)))
			out.Write(op.data)
		}
	}
	return out.Bytes()
}

func decodeDelta(delta []byte) ([]deltaOp, error) {
	if !bytes.HasPrefix(delta, deltaMagic) {
		return nil, errors.New("attachment delta: bad header")
	}
	rest := delta[len(deltaMagic):]

	opCount, size := binary.Uvarint(rest)
	if size <= 0 {
		return nil, errors.New("attachment delta: missing operation count")
	}
	rest = rest[size:]
	if opCount > uint64(len(delta)) {
		return nil, errors.New("attachment delta: operation count exceeds payload")
	}

	ops := make([]deltaOp, 0, opCount)
	for index := uint64(0); index < opCount; index++ {
		if len(rest) == 0 {
			return nil, errors.New("attachment delta: truncated operation")
		}
		kind := rest[0]
		rest = rest[1:]
		switch kind {
		case deltaOpCopy:
			start, size := binary.Uvarint(rest)
			if size <= 0 {
				return nil, errors.New("attachment delta: truncated copy start")
			}
			rest = rest[size:]
			count, size := binary.Uvarint(rest)
			if size <= 0 {
				return nil, errors.New("attachment delta: truncated copy count")
			}
			rest = rest[size:]
			ops = append(ops, deltaOp{kind: kind, start: int(start), count: int(count)})
		case deltaOpInsert:
			length, size := binary.Uvarint(rest)
			if size <= 0 {
				return nil, errors.New("attachment delta: truncated insert length")
			}
			rest = rest[size:]
			if length > uint64(len(rest)) {
				return nil, errors.New("attachment delta: insert exceeds payload")
			}
			ops = append(ops, deltaOp{kind: kind, data: rest[:length]})
			rest = rest[length:]
		default:
			return nil, fmt.Errorf("attachment delta: unknown operation %d", kind)
		}
	}
	if len(rest) != 0 {
		return nil, errors.New("attachment delta: trailing bytes")
	}
	return ops, nil
}

func writeUvarint(out *bytes.Buffer, value uint64) {
	var buffer [binary.MaxVarintLen64]byte
	size := binary.PutUvarint(buffer[:], value)
	out.Write(buffer[:size])
}

// splitLines splits content into lines that keep their terminators. A final
// line without a newline is kept as-is, so joining the result reproduces the
// input byte for byte.
func splitLines(content []byte) [][]byte {
	lines := make([][]byte, 0, bytes.Count(content, []byte("\n"))+1)
	for len(content) > 0 {
		index := bytes.IndexByte(content, '\n')
		if index < 0 {
			lines = append(lines, content)
			break
		}
		lines = append(lines, content[:index+1])
		content = content[index+1:]
	}
	return lines
}

func joinLines(lines [][]byte) []byte {
	size := 0
	for _, line := range lines {
		size += len(line)
	}
	joined := make([]byte, 0, size)
	for _, line := range lines {
		joined = append(joined, line...)
	}
	return joined
}

func lineHash(line []byte) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	hash := uint64(offset64)
	for _, b := range line {
		hash ^= uint64(b)
		hash *= prime64
	}
	return hash
}
