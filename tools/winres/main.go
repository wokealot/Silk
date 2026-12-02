package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	langEnUS    = 0x0409
)

type icon struct {
	size int
	data []byte
}

func loadIcons(paths []string) ([]icon, error) {
	var icons []icon
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if cfg.Width != cfg.Height || cfg.Width > 256 {
			return nil, fmt.Errorf("%s: icons must be square and at most 256px", p)
		}
		icons = append(icons, icon{size: cfg.Width, data: b})
	}
	sort.Slice(icons, func(i, j int) bool { return icons[i].size < icons[j].size })
	return icons, nil
}

func groupIcon(icons []icon) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, [3]uint16{0, 1, uint16(len(icons))})
	for i, ic := range icons {
		side := byte(ic.size)
		if ic.size == 256 {
			side = 0
		}
		b.Write([]byte{side, side, 0, 0})
		binary.Write(&b, binary.LittleEndian, uint16(1))
		binary.Write(&b, binary.LittleEndian, uint16(32))
		binary.Write(&b, binary.LittleEndian, uint32(len(ic.data)))
		binary.Write(&b, binary.LittleEndian, uint16(i+1))
	}
	return b.Bytes()
}

type leaf struct {
	typ, id uint32
	data    []byte
}

func align(n, to int) int { return (n + to - 1) / to * to }

func section(leaves []leaf) (raw []byte, relocs []uint32) {
	types := map[uint32][]leaf{}
	var order []uint32
	for _, l := range leaves {
		if _, ok := types[l.typ]; !ok {
			order = append(order, l.typ)
		}
		types[l.typ] = append(types[l.typ], l)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })

	dirSize := func(entries int) int { return 16 + 8*entries }
	off := dirSize(len(order))
	typeOff := map[uint32]int{}
	for _, t := range order {
		typeOff[t] = off
		off += dirSize(len(types[t]))
	}
	langOff := make([]int, len(leaves))
	idx := 0
	for _, t := range order {
		for range types[t] {
			langOff[idx] = off
			off += dirSize(1)
			idx++
		}
	}
	entryOff := make([]int, len(leaves))
	for i := range leaves {
		entryOff[i] = off
		off += 16
	}
	dataOff := make([]int, len(leaves))
	idx = 0
	for _, t := range order {
		for _, l := range types[t] {
			off = align(off, 8)
			dataOff[idx] = off
			off += len(l.data)
			idx++
		}
	}

	buf := make([]byte, align(off, 8))
	le := binary.LittleEndian
	dir := func(at, entries int) {
		le.PutUint16(buf[at+14:], uint16(entries))
	}
	entry := func(at int, id uint32, target int, sub bool) {
		le.PutUint32(buf[at:], id)
		v := uint32(target)
		if sub {
			v |= 0x80000000
		}
		le.PutUint32(buf[at+4:], v)
	}

	dir(0, len(order))
	for i, t := range order {
		entry(16+8*i, t, typeOff[t], true)
	}
	idx = 0
	for _, t := range order {
		dir(typeOff[t], len(types[t]))
		for i, l := range types[t] {
			entry(typeOff[t]+16+8*i, l.id, langOff[idx], true)
			dir(langOff[idx], 1)
			entry(langOff[idx]+16, langEnUS, entryOff[idx], false)
			le.PutUint32(buf[entryOff[idx]:], uint32(dataOff[idx]))
			le.PutUint32(buf[entryOff[idx]+4:], uint32(len(l.data)))
			relocs = append(relocs, uint32(entryOff[idx]))
			copy(buf[dataOff[idx]:], l.data)
			idx++
		}
	}
	return buf, relocs
}

func coff(raw []byte, relocs []uint32) []byte {
	const headerSize, sectionSize, relocSize, symbolSize = 20, 40, 10, 18
	rawAt := headerSize + sectionSize
	relocAt := rawAt + len(raw)
	symAt := relocAt + relocSize*len(relocs)

	var b bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&b, le, uint16(0x8664))
	binary.Write(&b, le, uint16(1))
	binary.Write(&b, le, uint32(0))
	binary.Write(&b, le, uint32(symAt))
	binary.Write(&b, le, uint32(1))
	binary.Write(&b, le, uint16(0))
	binary.Write(&b, le, uint16(0))

	b.WriteString(".rsrc\x00\x00\x00")
	binary.Write(&b, le, uint32(0))
	binary.Write(&b, le, uint32(0))
	binary.Write(&b, le, uint32(len(raw)))
	binary.Write(&b, le, uint32(rawAt))
	binary.Write(&b, le, uint32(relocAt))
	binary.Write(&b, le, uint32(0))
	binary.Write(&b, le, uint16(len(relocs)))
	binary.Write(&b, le, uint16(0))
	binary.Write(&b, le, uint32(0x40000040))

	b.Write(raw)
	for _, r := range relocs {
		binary.Write(&b, le, r)
		binary.Write(&b, le, uint32(0))
		binary.Write(&b, le, uint16(3))
	}

	b.WriteString(".rsrc\x00\x00\x00")
	binary.Write(&b, le, uint32(0))
	binary.Write(&b, le, int16(1))
	binary.Write(&b, le, uint16(0))
	b.WriteByte(3)
	b.WriteByte(0)
	binary.Write(&b, le, uint32(4))
	return b.Bytes()
}

func Build(paths []string) ([]byte, error) {
	icons, err := loadIcons(paths)
	if err != nil {
		return nil, err
	}
	var leaves []leaf
	for i, ic := range icons {
		leaves = append(leaves, leaf{typ: rtIcon, id: uint32(i + 1), data: ic.data})
	}
	leaves = append(leaves, leaf{typ: rtGroupIcon, id: 1, data: groupIcon(icons)})
	raw, relocs := section(leaves)
	return coff(raw, relocs), nil
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: winres out.syso icon.png...")
		os.Exit(2)
	}
	var paths []string
	for _, pattern := range os.Args[2:] {
		matches, _ := filepath.Glob(pattern)
		paths = append(paths, matches...)
	}
	b, err := Build(paths)
	if err != nil {
		fmt.Fprintln(os.Stderr, "winres:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(os.Args[1], b, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "winres:", err)
		os.Exit(1)
	}
}
