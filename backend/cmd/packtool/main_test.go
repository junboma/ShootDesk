package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"fmt"
	"io"
	"strings"
	"testing"
)

func rawTar(entries []entry) []byte {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, v := range entries {
		h := v.header
		h.Size = int64(len(v.data))
		if e := tw.WriteHeader(&h); e != nil {
			panic(e)
		}
		tw.Write(v.data)
	}
	tw.Close()
	return b.Bytes()
}
func TestUnsignedExecutablePermissionsAndChecksum(t *testing.T) {
	binary := []byte{0x7f, 'E', 'L', 'F', 2, 1, 1}
	inner := rawTar([]entry{{tar.Header{Name: "bin/lumotionflow", Mode: 0666}, binary}, {tar.Header{Name: "www/app.js", Mode: 0666}, []byte("const application = true;")}, {tar.Header{Name: "setup.sh", Mode: 0666}, []byte("#!/bin/bash\r\nexit 0\r\n")}})
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	gz.Write(inner)
	gz.Close()
	manifest := []byte("appname = lumotionflow\nversion = 0.2.0\nchecksum = old\n")
	unsigned := rawTar([]entry{{tar.Header{Name: "app.tgz", Mode: 0666}, compressed.Bytes()}, {tar.Header{Name: "manifest", Mode: 0666}, manifest}, {tar.Header{Name: "cmd/main", Mode: 0666}, []byte("#!/bin/bash\nexit 0\n")}})
	var wrapped bytes.Buffer
	zip := gzip.NewWriter(&wrapped)
	zip.Write(unsigned)
	zip.Close()
	fixedZip, e := normalize(wrapped.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	zipReader, e := gzip.NewReader(bytes.NewReader(fixedZip))
	if e != nil {
		t.Fatal(e)
	}
	normalizedTar, e := io.ReadAll(zipReader)
	zipReader.Close()
	if e != nil {
		t.Fatal(e)
	}
	zippedEntries, e := readTar(bytes.NewReader(normalizedTar))
	if e != nil || zippedEntries[2].header.Mode != 0755 {
		t.Fatal("compressed FPK not normalized", e)
	}
	fixed, e := normalize(unsigned)
	if e != nil {
		t.Fatal(e)
	}
	outer, e := readTar(bytes.NewReader(fixed))
	if e != nil {
		t.Fatal(e)
	}
	if outer[2].header.Mode != 0755 {
		t.Fatal("script not executable")
	}
	sum := md5.Sum(outer[0].data)
	if !strings.Contains(string(outer[1].data), fmt.Sprintf("checksum = %x", sum)) {
		t.Fatal("checksum mismatch")
	}
	reader, e := gzip.NewReader(bytes.NewReader(outer[0].data))
	if e != nil {
		t.Fatal(e)
	}
	content, e := io.ReadAll(reader)
	if e != nil {
		t.Fatal(e)
	}
	reader.Close()
	files, e := readTar(bytes.NewReader(content))
	if e != nil {
		t.Fatal(e)
	}
	if files[0].header.Mode != 0755 || !bytes.Equal(files[0].data, binary) {
		t.Fatal("binary changed or not executable")
	}
	if files[1].header.Mode != 0644 {
		t.Fatal("static file permissions")
	}
	if bytes.Contains(files[2].data, []byte("\r")) {
		t.Fatal("sourced script retained Windows line endings")
	}
	signed := rawTar(append(outer, entry{tar.Header{Name: "META-INF/signature.json", Mode: 0644}, []byte("signature")}))
	if _, e = normalize(signed); e == nil {
		t.Fatal("modified signed package")
	}
}
