package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kovidgoyal/imaging"
)

var _ = fmt.Print

func main() {
	var err error
	defer func() {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}()
	if len(os.Args) == 1 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/demo input-file [output-file]")
		os.Exit(1)
	}
	img, err := imaging.OpenAll(os.Args[1], imaging.Backends(imaging.GO_IMAGE))
	if err != nil {
		return
	}
	ext := ".png"
	if len(img.Frames) > 1 {
		ext = ".apng"
	}
	output_file := os.Args[1] + ext
	if len(os.Args) == 3 {
		output_file = os.Args[2]
	}
	out, err := os.OpenFile(output_file, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return
	}
	format := "PNG"
	if strings.EqualFold(filepath.Ext(output_file), ".jxl") {
		format = "JPEG XL"
		err = img.EncodeAsJXL(out)
	} else {
		err = img.EncodeAsPNG(out)
	}
	if err == nil {
		fmt.Println(format, "saved to:", output_file)
	}
}
