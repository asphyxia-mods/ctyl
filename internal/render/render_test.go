package render

import (
	"strings"
	"testing"

	"ctyl/internal/policy"
)

func TestRenderVendorMelangeIncludesFontsLocalKeyringAndJDK8Layout(t *testing.T) {
	recipe, err := RenderVendorMelange(VendorInput{
		Line:         policy.Line{Major: 8, Tag: "java_8"},
		Distribution: "corretto",
		Version:      "8.514.08.1",
		License:      "GPL-2.0-with-classpath-exception",
		Archives: []VendorArchive{
			{Arch: "x86_64", File: "corretto-8-x86_64.tar.gz", SHA256: strings.Repeat("a", 64), TopDir: "amazon-corretto-8.514.08.1-linux-x64"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := string(recipe)
	for _, want := range []string{
		"- java-cacerts",
		"- libfontconfig1",
		"- ttf-dejavu",
		"- ./keys/wolfi-signing.rsa.pub",
		`"$dest/jre/bin"`,
		`"$dest/jre/lib/security/cacerts"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("recipe missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "https://packages.wolfi.dev/os/wolfi-signing.rsa.pub") {
		t.Errorf("recipe still references unpinned remote Wolfi keyring:\n%s", got)
	}
}
