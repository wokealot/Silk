package main

import (
	"encoding/binary"
	"testing"
)

func TestBuildWritesOneRelocatedRsrcSection(t *testing.T) {
	b, err := Build([]string{"../../cmd/silk/winres/icon-16.png", "../../cmd/silk/winres/icon-256.png"})
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if le.Uint16(b[0:]) != 0x8664 || le.Uint16(b[2:]) != 1 {
		t.Fatalf("bad coff header %x", b[:4])
	}
	if string(b[20:25]) != ".rsrc" {
		t.Fatalf("section name %q", b[20:28])
	}
	if relocs := le.Uint16(b[20+32:]); relocs != 3 {
		t.Fatalf("want 3 relocations (2 icons + group), got %d", relocs)
	}
}
