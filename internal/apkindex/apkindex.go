// Package apkindex reads signed APKINDEX.tar.gz repository indexes.
package apkindex

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Versions returns every version the index lists for each wanted package
// name. A signed index is a signature tar segment followed by the index tar,
// each in its own gzip member; both readers handle that concatenation.
func Versions(r io.Reader, wanted map[string]bool) (map[string][]string, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("APKINDEX: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("APKINDEX: archive has no APKINDEX entry")
		}
		if err != nil {
			return nil, fmt.Errorf("APKINDEX: %w", err)
		}
		if h.Name == "APKINDEX" {
			return parseIndex(tr, wanted)
		}
	}
}

func parseIndex(r io.Reader, wanted map[string]bool) (map[string][]string, error) {
	out := map[string][]string{}
	var name, version string
	flush := func() {
		if wanted[name] && version != "" {
			out[name] = append(out[name], version)
		}
		name, version = "", ""
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			flush()
		case strings.HasPrefix(line, "P:"):
			name = line[2:]
		case strings.HasPrefix(line, "V:"):
			version = line[2:]
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("APKINDEX: %w", err)
	}
	flush()
	return out, nil
}
