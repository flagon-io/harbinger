// Package geoiptest writes small city databases in the MaxMind DB format, for tests: a few networks and the places
// they're at, so a test opens a real file with geoip.Open, never a stand-in for the reader, and the repository carries
// no real database.
package geoiptest

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Place is where a network is, as a city database records it. An empty Region or City is left out.
type Place struct {
	Country string
	Region  string
	City    string
}

// Write writes a city database of type DBIP-City-Lite holding networks, and returns its path, in a directory the test
// removes. IPv4 networks are kept where city databases keep them, at ::/96.
func Write(tb testing.TB, networks map[netip.Prefix]Place) string {
	tb.Helper()
	return WriteType(tb, "DBIP-City-Lite", networks)
}

// WriteType is Write with the database's type: a MaxMind one's, say, or one that isn't a city database.
func WriteType(tb testing.TB, databaseType string, networks map[netip.Prefix]Place) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "city.mmdb")
	if err := os.WriteFile(path, build(databaseType, networks), 0o600); err != nil {
		tb.Fatal(err)
	}
	return path
}

// node is one of the search tree's: each side either another node, a record in the data section, or nothing.
type node struct {
	child [2]*node
	data  [2]int // the record's index plus one; 0 is none
	id    int
}

func build(databaseType string, networks map[netip.Prefix]Place) []byte {
	prefixes := make([]netip.Prefix, 0, len(networks))
	for p := range networks {
		prefixes = append(prefixes, p.Masked())
	}
	sort.Slice(prefixes, func(i, j int) bool { return prefixes[i].String() < prefixes[j].String() })

	// The data section: each place's record, and where it starts.
	var data bytes.Buffer
	offsets := make([]int, 0, len(prefixes))
	root := &node{}
	for i, p := range prefixes {
		offsets = append(offsets, data.Len())
		writeRecord(&data, networks[p])
		insert(root, p, i+1)
	}

	// Number the nodes breadth first, the root 0.
	var nodes []*node
	queue := []*node{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		n.id = len(nodes)
		nodes = append(nodes, n)
		for _, c := range n.child {
			if c != nil {
				queue = append(queue, c)
			}
		}
	}
	count := len(nodes)

	var out bytes.Buffer
	for _, n := range nodes {
		for side := range 2 {
			value := count // nothing here
			switch {
			case n.child[side] != nil:
				value = n.child[side].id
			case n.data[side] != 0:
				value = count + 16 + offsets[n.data[side]-1]
			}
			out.Write([]byte{byte(value >> 16), byte(value >> 8), byte(value)}) //nolint:gosec // a 24-bit record, cut to its bytes
		}
	}
	out.Write(make([]byte, 16))
	out.Write(data.Bytes())
	out.WriteString("\xAB\xCD\xEFMaxMind.com")
	writeMap(&out, 9)
	writeString(&out, "binary_format_major_version")
	writeUint(&out, 5, 2)
	writeString(&out, "binary_format_minor_version")
	writeUint(&out, 5, 0)
	writeString(&out, "build_epoch")
	writeUint(&out, 9, 1765497600)
	writeString(&out, "database_type")
	writeString(&out, databaseType)
	writeString(&out, "description")
	writeMap(&out, 1)
	writeString(&out, "en")
	writeString(&out, "A test city database")
	writeString(&out, "ip_version")
	writeUint(&out, 5, 6)
	writeString(&out, "languages")
	out.Write([]byte{1, 11 - 7}) // an array of one
	writeString(&out, "en")
	writeString(&out, "node_count")
	writeUint(&out, 6, uint64(count))
	writeString(&out, "record_size")
	writeUint(&out, 5, 24)
	return out.Bytes()
}

// insert puts the record numbered data at p in the tree: an IPv4 network under ::/96.
func insert(root *node, p netip.Prefix, data int) {
	bits := p.Bits()
	addr := p.Addr().As16()
	if p.Addr().Is4() {
		v4 := p.Addr().As4()
		addr = [16]byte{12: v4[0], 13: v4[1], 14: v4[2], 15: v4[3]}
		bits += 96
	}
	n := root
	for i := range bits {
		side := int(addr[i/8]>>(7-i%8)) & 1
		if i == bits-1 {
			n.data[side] = data
			return
		}
		if n.child[side] == nil {
			n.child[side] = &node{}
		}
		n = n.child[side]
	}
}

// writeRecord writes a place as a city database records it.
func writeRecord(b *bytes.Buffer, p Place) {
	fields := 1
	if p.Region != "" {
		fields++
	}
	if p.City != "" {
		fields++
	}
	writeMap(b, fields)
	writeString(b, "country")
	writeMap(b, 1)
	writeString(b, "iso_code")
	writeString(b, p.Country)
	if p.Region != "" {
		writeString(b, "subdivisions")
		b.Write([]byte{1, 11 - 7}) // an array of one
		writeNames(b, p.Region)
	}
	if p.City != "" {
		writeString(b, "city")
		writeNames(b, p.City)
	}
}

func writeNames(b *bytes.Buffer, en string) {
	writeMap(b, 1)
	writeString(b, "names")
	writeMap(b, 1)
	writeString(b, "en")
	writeString(b, en)
}

// writeControl writes a field's type and size: types past 7 in a byte of their own.
func writeControl(b *bytes.Buffer, kind byte, size int) {
	first := kind << 5
	if kind > 7 {
		first = 0
	}
	switch {
	case size < 29:
		b.WriteByte(first | byte(size)) //nolint:gosec // size is under 29 here
	case size < 285:
		b.WriteByte(first | 29)
	default:
		b.WriteByte(first | 30)
	}
	if kind > 7 {
		b.WriteByte(kind - 7)
	}
	switch {
	case size < 29:
	case size < 285:
		b.WriteByte(byte(size - 29))
	default:
		_ = binary.Write(b, binary.BigEndian, uint16(size-285)) //nolint:gosec // the test's strings are short
	}
}

func writeString(b *bytes.Buffer, s string) {
	writeControl(b, 2, len(s))
	b.WriteString(s)
}

func writeMap(b *bytes.Buffer, pairs int) { writeControl(b, 7, pairs) }

// writeUint writes v as an unsigned integer of kind (5, 6 or 9: 16, 32 or 64 bits), in as few bytes as it takes.
func writeUint(b *bytes.Buffer, kind byte, v uint64) {
	var raw []byte
	for x := v; x > 0; x >>= 8 {
		raw = append([]byte{byte(x)}, raw...)
	}
	writeControl(b, kind, len(raw))
	b.Write(raw)
}
