package ipdb

import (
	"encoding/binary"
	"encoding/json"
	"testing"
)

func buildTestIPDB(t *testing.T, ipVersion uint16, nodes [][2]uint32, dataSection []byte) []byte {
	t.Helper()

	nodeCount := len(nodes)
	treeBytes := make([]byte, nodeCount*8)
	for i, n := range nodes {
		binary.BigEndian.PutUint32(treeBytes[i*8:i*8+4], n[0])
		binary.BigEndian.PutUint32(treeBytes[i*8+4:i*8+8], n[1])
	}

	meta := MetaData{
		Build:     1535696240,
		IPVersion: ipVersion,
		Languages: map[string]int{"CN": 0},
		NodeCount: nodeCount,
		TotalSize: len(treeBytes) + len(dataSection),
		Fields:    []string{"country_name"},
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal meta: %v", err)
	}

	out := make([]byte, 4+len(metaBytes)+len(treeBytes)+len(dataSection))
	binary.BigEndian.PutUint32(out[0:4], uint32(len(metaBytes)))
	copy(out[4:], metaBytes)
	copy(out[4+len(metaBytes):], treeBytes)
	copy(out[4+len(metaBytes)+len(treeBytes):], dataSection)
	return out
}

func makeRecordSection(record string) []byte {
	// Standard IPDB 16-byte zero separator followed by 2-byte big-endian length + record.
	sec := make([]byte, 16+2+len(record))
	binary.BigEndian.PutUint16(sec[16:18], uint16(len(record)))
	copy(sec[18:], record)
	return sec
}

func TestSearchStopsAtNodeCountSentinel_IPv6(t *testing.T) {
	// Only prefix 2000::/4 (bits 0010) maps to "FOUND"; all other branches point to nodeCount (4).
	const nodeCount = 4
	const foundPtr = nodeCount + 16
	nodes := [][2]uint32{
		{1, nodeCount},        // bit 0: 0->node 1, 1->not found
		{2, nodeCount},        // bit 1: 0->node 2, 1->not found
		{nodeCount, 3},        // bit 2: 0->not found, 1->node 3
		{foundPtr, nodeCount}, // bit 3: 0->FOUND, 1->not found
	}

	raw := buildTestIPDB(t, IPv6, nodes, makeRecordSection("FOUND"))
	city, err := NewCityFromBytes(raw)
	if err != nil {
		t.Fatalf("NewCityFromBytes failed: %v", err)
	}

	got, err := city.Find("2000::1", "CN")
	if err != nil {
		t.Fatalf("expected 2000::1 to match, got err: %v", err)
	}
	if len(got) != 1 || got[0] != "FOUND" {
		t.Fatalf("expected [FOUND], got %v", got)
	}

	// 8800::1 starts with bits 1000 1000 ...
	// bit 0 = 1 hits nodeCount (not found).
	// If search does not stop at node == nodeCount, bit 1 reads the zero separator -> node 0,
	// and bits 2..5 (0010) falsely match 2000::/4 ("FOUND").
	for _, missing := range []string{"8800::1", "c800::1"} {
		res, err := city.Find(missing, "CN")
		if err != ErrDataNotExists {
			t.Fatalf("ip %s: expected ErrDataNotExists, got res=%v err=%v", missing, res, err)
		}
	}
}

func TestSearchStopsAtNodeCountSentinel_IPv4(t *testing.T) {
	// Dual-stack tree: ::ffff:0:0/96 leads to node 96 (v4offset).
	// Node 0 right branch (IPv6 8000::/1) maps to "V6_HIGH".
	// Node 96 (IPv4): 0.0.0.0/1 -> "V4_LOW", 128.0.0.0/1 -> nodeCount (not found).
	const nodeCount = 97
	const v4LowPtr = uint32(nodeCount + 16)
	const v6HighPtr = uint32(nodeCount + 16 + 2 + len("V4_LOW"))
	nodes := make([][2]uint32, nodeCount)
	for i := 0; i < 96; i++ {
		if i < 80 {
			nodes[i] = [2]uint32{uint32(i + 1), nodeCount}
		} else {
			nodes[i] = [2]uint32{nodeCount, uint32(i + 1)}
		}
	}
	nodes[0][1] = v6HighPtr
	nodes[96] = [2]uint32{v4LowPtr, nodeCount}

	dataSection := makeRecordSection("V4_LOW")
	v6Rec := make([]byte, 2+len("V6_HIGH"))
	binary.BigEndian.PutUint16(v6Rec[0:2], uint16(len("V6_HIGH")))
	copy(v6Rec[2:], "V6_HIGH")
	dataSection = append(dataSection, v6Rec...)

	raw := buildTestIPDB(t, IPv4|IPv6, nodes, dataSection)
	city, err := NewCityFromBytes(raw)
	if err != nil {
		t.Fatalf("NewCityFromBytes failed: %v", err)
	}

	got, err := city.Find("1.1.1.1", "CN")
	if err != nil {
		t.Fatalf("expected 1.1.1.1 to match, got err: %v", err)
	}
	if len(got) != 1 || got[0] != "V4_LOW" {
		t.Fatalf("expected [V4_LOW], got %v", got)
	}

	// 160.0.0.1 starts with bits 1010 ...
	// bit 0 = 1 hits nodeCount; without stopping at node == nodeCount,
	// bit 1 resets node to 0 (IPv6 root) and bit 2 = 1 falsely matches V6_HIGH.
	res, err := city.Find("160.0.0.1", "CN")
	if err != ErrDataNotExists {
		t.Fatalf("expected ErrDataNotExists for 160.0.0.1, got res=%v err=%v", res, err)
	}
}

func TestSearchStopsAtNodeCountSentinel_NoDataPaddingNoPanic(t *testing.T) {
	// Empty data section (len == 0) with root pointing directly to nodeCount (1).
	// If search calls readNode(nodeCount, bit), it panics with slice bounds out of range.
	nodes := [][2]uint32{
		{1, 1},
	}
	raw := buildTestIPDB(t, IPv4|IPv6, nodes, nil)
	city, err := NewCityFromBytes(raw)
	if err != nil {
		t.Fatalf("NewCityFromBytes failed: %v", err)
	}

	if res, err := city.Find("1.1.1.1", "CN"); err != ErrDataNotExists {
		t.Fatalf("IPv4 expected ErrDataNotExists, got res=%v err=%v", res, err)
	}
	if res, err := city.Find("2001:db8::1", "CN"); err != ErrDataNotExists {
		t.Fatalf("IPv6 expected ErrDataNotExists, got res=%v err=%v", res, err)
	}
}
