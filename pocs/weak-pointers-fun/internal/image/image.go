package image

import "fmt"

type Image struct {
	Name   string
	Pixels []byte
}

func Render(id, size int) *Image {
	pixels := make([]byte, size)
	for i := range pixels {
		pixels[i] = byte(id + i)
	}
	return &Image{Name: fmt.Sprintf("img-%04d", id), Pixels: pixels}
}
