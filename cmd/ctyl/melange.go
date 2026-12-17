package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

func cmdMelangePins(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: ctyl melange-pins <tested.apk>")
	}
	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	pins, err := melangePins(f)
	if err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	fmt.Println(strings.Join(pins, ","))
	return nil
}

var exactAPK = regexp.MustCompile(`^[a-zA-Z0-9_+.-]+=[a-zA-Z0-9_+.-]+$`)

func melangePins(r io.Reader) ([]string, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("missing .melange.yaml")
		}
		if err != nil {
			return nil, err
		}
		if h.Name != ".melange.yaml" {
			continue
		}
		var recipe struct {
			Environment struct {
				Contents struct {
					Packages []string
				}
			}
		}
		if err := yaml.NewDecoder(tr).Decode(&recipe); err != nil {
			return nil, err
		}
		pins := recipe.Environment.Contents.Packages
		if len(pins) == 0 {
			return nil, errors.New("missing melange build packages")
		}
		for _, pin := range pins {
			if !exactAPK.MatchString(pin) {
				return nil, fmt.Errorf("expected exact build package version, got %q", pin)
			}
		}
		return pins, nil
	}
}
