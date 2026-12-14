package apkindex

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"reflect"
	"testing"
)

// signedIndex mimics abuild-sign output: a signature tar segment without
// end-of-archive blocks, then the index tar, each in its own gzip member.
func signedIndex(t *testing.T, index string) []byte {
	t.Helper()
	member := func(files map[string]string, order []string, terminate bool) []byte {
		var tarBuf bytes.Buffer
		tw := tar.NewWriter(&tarBuf)
		for _, name := range order {
			body := files[name]
			if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
				t.Fatal(err)
			}
			tw.Write([]byte(body))
		}
		tw.Flush()
		segment := tarBuf.Bytes()
		if terminate {
			tw.Close()
			segment = tarBuf.Bytes()
		}
		var gzBuf bytes.Buffer
		gw := gzip.NewWriter(&gzBuf)
		gw.Write(segment)
		gw.Close()
		return gzBuf.Bytes()
	}
	signature := member(map[string]string{".SIGN.RSA256.test.rsa.pub": "sig"}, []string{".SIGN.RSA256.test.rsa.pub"}, false)
	body := member(map[string]string{"APKINDEX": index, "DESCRIPTION": ""}, []string{"APKINDEX", "DESCRIPTION"}, true)
	return append(signature, body...)
}

func TestVersionsReadsSignedIndex(t *testing.T) {
	index := "C:Q1a=\nP:glibc\nV:2.44-r35\nA:x86_64\n\n" +
		"C:Q1b=\nP:openjdk-21\nV:21.0.13.1-r0\n\n" +
		"C:Q1c=\nP:glibc\nV:2.44-r36\nA:x86_64\n\n" +
		"C:Q1d=\nP:busybox\nV:1.37.0-r1\n"
	got, err := Versions(bytes.NewReader(signedIndex(t, index)), map[string]bool{"glibc": true, "busybox": true})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"glibc": {"2.44-r35", "2.44-r36"}, "busybox": {"1.37.0-r1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestVersionsRejectsArchiveWithoutIndex(t *testing.T) {
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	tw := tar.NewWriter(gw)
	tw.WriteHeader(&tar.Header{Name: "DESCRIPTION", Mode: 0o644})
	tw.Close()
	gw.Close()
	if _, err := Versions(&gzBuf, map[string]bool{"glibc": true}); err == nil {
		t.Fatal("expected an error for an archive without APKINDEX")
	}
}
