package core

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand/v2"
)

// Five-bit rows for the seven rows of each digit.
var captchaGlyphs = [10][7]uint8{
	{14, 17, 19, 21, 25, 17, 14},
	{4, 12, 4, 4, 4, 4, 14},
	{14, 17, 1, 2, 4, 8, 31},
	{30, 1, 1, 14, 1, 1, 30},
	{2, 6, 10, 18, 31, 2, 2},
	{31, 16, 16, 30, 1, 1, 30},
	{14, 16, 16, 30, 17, 17, 14},
	{31, 1, 2, 4, 8, 8, 8},
	{14, 17, 17, 14, 17, 17, 14},
	{14, 17, 17, 15, 1, 1, 14},
}

func renderCaptcha(digits string) ([]byte, error) {
	const width, height = 176, 60
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 248, G: 247, B: 242, A: 255}), image.Point{}, draw.Src)
	for range 230 {
		x, y := rand.IntN(width), rand.IntN(height)
		shade := uint8(150 + rand.IntN(90))
		img.SetRGBA(x, y, color.RGBA{R: shade, G: shade, B: shade, A: 255})
	}
	for i := range digits {
		x, y := 20+i*33+rand.IntN(5), 27+rand.IntN(7)
		angle := (rand.Float64() - 0.5) * 0.48
		ink := color.RGBA{R: uint8(18 + rand.IntN(42)), G: uint8(32 + rand.IntN(46)), B: uint8(58 + rand.IntN(52)), A: 255}
		drawCaptchaDigit(img, captchaGlyphs[digits[i]-'0'], x, y, angle, ink)
	}
	for range 3 {
		mid := 11 + rand.IntN(39)
		phase := rand.Float64() * 2 * math.Pi
		for x := 0; x < width; x++ {
			y := mid + int(7*math.Sin(float64(x)/23+phase))
			img.SetRGBA(x, y, color.RGBA{R: 123, G: 136, B: 142, A: 255})
		}
	}
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawCaptchaDigit(img *image.RGBA, glyph [7]uint8, centerX, centerY int, angle float64, ink color.RGBA) {
	const scale = 5
	sin, cos := math.Sincos(angle)
	for y := -22; y <= 22; y++ {
		for x := -20; x <= 20; x++ {
			u := float64(x)*cos + float64(y)*sin + 2.5*scale
			v := -float64(x)*sin + float64(y)*cos + 3.5*scale
			if u >= 0 && u < 5*scale && v >= 0 && v < 7*scale &&
				glyph[int(v)/scale]&(1<<uint(4-int(u)/scale)) != 0 {
				img.SetRGBA(centerX+x, centerY+y, ink)
			}
		}
	}
}
