package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"testing"
)

func TestMelangePins(t *testing.T) {
	for _, tc := range []struct{ packages, want string }{
		{"[busybox=1.38.0-r4, glibc-2.44=2.44-r36, go-1.27=1.27.5-r0]", "busybox=1.38.0-r4,glibc-2.44=2.44-r36,go-1.27=1.27.5-r0"},
		{"[]", ""},
		{"[busybox, glibc-2.44=2.44-r36]", ""},
		{"[busybox>=1.38]", ""},
		{"['busybox=1.38,other']", ""},
	} {
		t.Run(tc.packages, func(t *testing.T) {
			var apk bytes.Buffer
			gz := gzip.NewWriter(&apk)
			tw := tar.NewWriter(gz)
			recipe := "environment:\n  contents:\n    packages: " + tc.packages + "\ntest:\n  environment:\n    contents:\n      packages: [busybox]\n"
			if err := tw.WriteHeader(&tar.Header{Name: ".melange.yaml", Size: int64(len(recipe))}); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(tw, recipe); err != nil {
				t.Fatal(err)
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			got, err := melangePins(&apk)
			if (err != nil) != (tc.want == "") || strings.Join(got, ",") != tc.want {
				t.Fatalf("got %v, %v, want %q", got, err, tc.want)
			}
		})
	}
}
