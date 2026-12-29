package ico_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyne-io/image/ico"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDecodeBMP256 checks both alpha sources when a directory dimension wraps to zero.
func TestDecodeBMP256(t *testing.T) {
	for _, size := range []image.Point{image.Pt(256, 226), image.Pt(17, 256), image.Pt(256, 64)} {
		for _, bits := range []int{24, 32} {
			data := bmpIcon(size, bits)
			cfg, err := ico.DecodeConfig(bytes.NewReader(data))
			require.NoError(t, err)
			require.Equal(t, size, image.Pt(cfg.Width, cfg.Height))
			img, err := ico.Decode(bytes.NewReader(data))
			require.NoError(t, err)
			require.Equal(t, size, img.Bounds().Size())
			_, _, _, top := img.At(size.X-1, 0).RGBA()
			_, _, _, bottom := img.At(size.X-1, size.Y-1).RGBA()
			assert.EqualValues(t, 0xffff, top, "%v at %d bits", size, bits)
			assert.Zero(t, bottom, "%v at %d bits", size, bits)
		}
	}
}

// TestDecodeBMPMismatchedHeight preserves support for icons with an incorrect directory height.
func TestDecodeBMPMismatchedHeight(t *testing.T) {
	size := image.Pt(16, 16)
	data := bmpIcon(size, 32)
	data[7] = 15 // The directory understates the height stored in the bitmap.

	cfg, err := ico.DecodeConfig(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, size, image.Pt(cfg.Width, cfg.Height))

	img, err := ico.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, size, img.Bounds().Size())
}

// TestDecodeShortAlphaData rejects a bitmap smaller than its directory entry.
func TestDecodeShortAlphaData(t *testing.T) {
	data := bmpIcon(image.Pt(16, 16), 32)
	data[6] = 0 // The directory claims a width of 256.
	_, err := ico.Decode(bytes.NewReader(data))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

// bmpIcon builds a bottom-up bitmap with only the top-right pixel opaque.
func bmpIcon(size image.Point, bits int) []byte {
	stride := (size.X*bits + 31) / 32 * 4
	maskStride := (size.X + 31) / 32 * 4
	data := make([]byte, 22+40+(stride+maskStride)*size.Y)
	order := binary.LittleEndian
	data[2] = 1 // Icon type.
	data[4] = 1 // One directory entry.
	data[6] = byte(size.X)
	data[7] = byte(size.Y)
	data[10] = 1
	data[12] = byte(bits)
	order.PutUint32(data[14:], uint32(len(data)-22))
	data[18] = 22

	dib := data[22:]
	dib[0] = 40
	order.PutUint32(dib[4:], uint32(size.X))
	order.PutUint32(dib[8:], uint32(2*size.Y))
	dib[12] = 1
	dib[14] = byte(bits)
	pixels := dib[40:]
	if bits == 32 {
		pixels[stride*size.Y-1] = 0xff
	} else {
		mask := pixels[stride*size.Y:]
		for i := range mask {
			mask[i] = 0xff
		}
		x := size.X - 1
		mask[(size.Y-1)*maskStride+x/8] &^= 0x80 >> (x % 8)
	}
	return data
}

func TestDecodeAll(t *testing.T) {
	t.Parallel()
	assert := assert.New(t)
	files, _ := filepath.Glob("testdata/*.ico")
	for _, f := range files {
		t.Log("testing:", f)
		rd, err := os.Open(f)
		assert.NoError(err, f)
		images, err := ico.DecodeAll(rd)
		rd.Close()

		// Specific Testfile with no images should error
		if f == "testdata/DFONT.ico" {
			assert.Error(err, ico.ErrorNoEntries)
			continue
		}
		assert.NoError(err, f)
		if err != nil {
			continue
		}

		for i := range images {
			var dst string
			if len(images) == 1 {
				dst = f + ".png"
			} else {
				dst = f + fmt.Sprintf("-%d.png", i)
			}
			rd, err := os.Open(dst)
			assert.NoError(err, dst)
			dstImage, err := png.Decode(rd)
			assert.NoError(err, dst)
			rd.Close()
			if err != nil {
				continue
			}
			assert.Equal(images[i].Bounds(), dstImage.Bounds())
		}
	}
}

func TestDecodeHighestRes(t *testing.T) {
	expectedWidth := 32
	rd, err := os.Open("testdata/multi.ico")
	assert.NoError(t, err)
	defer rd.Close()
	image, err := ico.Decode(rd)
	assert.NoError(t, err)
	assert.Equal(t, expectedWidth, image.Bounds().Dx())
}
