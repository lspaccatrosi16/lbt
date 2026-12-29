package compress

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"io"
	"runtime"
)

const gzipBlockSize = 1 << 20

// gzipWriter writes a gzip stream, compressing blocks of it in parallel. Each
// block ends on a byte boundary, so the results can be joined into one stream.
// Close must be called, also after an error.
type gzipWriter struct {
	w     io.Writer
	block []byte
	crc   uint32
	size  uint32
	// results in the order they are written; its capacity limits the work in flight
	queue chan chan []byte
	done  chan error
}

func newGzipWriter(w io.Writer) *gzipWriter {
	z := &gzipWriter{
		w:     w,
		queue: make(chan chan []byte, runtime.NumCPU()),
		done:  make(chan error, 1),
	}
	go z.writeBlocks()
	return z
}

func (z *gzipWriter) writeBlocks() {
	// magic, deflate, no flags, no time, fastest level, unknown OS
	_, err := z.w.Write([]byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 4, 255})
	for res := range z.queue {
		data := <-res
		if err == nil {
			_, err = z.w.Write(data)
		}
	}
	z.done <- err
}

func (z *gzipWriter) Write(p []byte) (int, error) {
	n := len(p)
	z.crc = crc32.Update(z.crc, crc32.IEEETable, p)
	z.size += uint32(n)
	for len(p) > 0 {
		if z.block == nil {
			z.block = make([]byte, 0, gzipBlockSize)
		}
		c := min(len(p), gzipBlockSize-len(z.block))
		z.block = append(z.block, p[:c]...)
		p = p[c:]
		if len(z.block) == gzipBlockSize {
			z.compressBlock(false)
		}
	}
	return n, nil
}

func (z *gzipWriter) compressBlock(last bool) {
	block := z.block
	z.block = nil
	res := make(chan []byte, 1)
	z.queue <- res
	go func() {
		// writing to a buffer cannot fail, and the level is valid
		out := bytes.NewBuffer(nil)
		fw, _ := flate.NewWriter(out, flate.BestSpeed)
		fw.Write(block)
		if last {
			fw.Close()
		} else {
			fw.Flush()
		}
		res <- out.Bytes()
	}()
}

func (z *gzipWriter) Close() error {
	z.compressBlock(true)
	close(z.queue)
	if err := <-z.done; err != nil {
		return err
	}
	trailer := binary.LittleEndian.AppendUint32(nil, z.crc)
	trailer = binary.LittleEndian.AppendUint32(trailer, z.size)
	_, err := z.w.Write(trailer)
	return err
}
