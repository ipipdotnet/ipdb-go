package ipdb

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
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

func buildTestIPDBWithFields(t *testing.T, ipVersion uint16, fields []string, nodes [][2]uint32, dataSection []byte) []byte {
	t.Helper()

	nodeCount := len(nodes)
	treeBytes := make([]byte, nodeCount*8)
	for i, n := range nodes {
		binary.BigEndian.PutUint32(treeBytes[i*8:i*8+4], n[0])
		binary.BigEndian.PutUint32(treeBytes[i*8+4:i*8+8], n[1])
	}

	meta := MetaData{
		Build:     1700000000,
		IPVersion: ipVersion,
		Languages: map[string]int{"CN": 0},
		NodeCount: nodeCount,
		TotalSize: len(treeBytes) + len(dataSection),
		Fields:    fields,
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

func makeIPv4SingleRecordDB(t *testing.T, fields []string, record string) []byte {
	t.Helper()
	const nodeCount = 97
	const ptr = uint32(nodeCount + 16)
	nodes := make([][2]uint32, nodeCount)
	for i := 0; i < 96; i++ {
		if i < 80 {
			nodes[i] = [2]uint32{uint32(i + 1), nodeCount}
		} else {
			nodes[i] = [2]uint32{nodeCount, uint32(i + 1)}
		}
	}
	nodes[96] = [2]uint32{ptr, ptr}
	return buildTestIPDBWithFields(t, IPv4, fields, nodes, makeRecordSection(record))
}

func TestCityConcurrentReload(t *testing.T) {
	dir := t.TempDir()
	fileA := filepath.Join(dir, "city_a.ipdb")
	fileB := filepath.Join(dir, "city_b.ipdb")

	rawA := makeIPv4SingleRecordDB(t, []string{"country_name", "region_name", "city_name"}, "CN\tBJ\tBeijing")
	rawB := makeIPv4SingleRecordDB(t, []string{"country_name"}, "US")

	if err := os.WriteFile(fileA, rawA, 0600); err != nil {
		t.Fatalf("write fileA: %v", err)
	}
	if err := os.WriteFile(fileB, rawB, 0600); err != nil {
		t.Fatalf("write fileB: %v", err)
	}

	db, err := NewCity(fileA)
	if err != nil {
		t.Fatalf("NewCity failed: %v", err)
	}

	var wg sync.WaitGroup
	stop := make(chan struct{})
	errCh := make(chan error, 16)

	reportErr := func(err error) {
		select {
		case errCh <- err:
		default:
		}
	}

	// Concurrent readers across all query & metadata methods
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				m, err := db.FindMap("1.1.1.1", "CN")
				if err != nil {
					reportErr(err)
					return
				}
				if !(m["country_name"] == "CN" && m["city_name"] == "Beijing" || m["country_name"] == "US" && len(m) == 1) {
					reportErr(ErrDatabaseError)
					return
				}

				info, err := db.FindInfo("1.1.1.1", "CN")
				if err != nil {
					reportErr(err)
					return
				}
				if !(info.CountryName == "CN" && info.CityName == "Beijing" || info.CountryName == "US" && info.CityName == "") {
					reportErr(ErrDatabaseError)
					return
				}

				if _, err := db.Find("1.1.1.1", "CN"); err != nil {
					reportErr(err)
					return
				}

				fields := db.Fields()
				if len(fields) > 0 {
					// Mutate returned copy to verify it cannot corrupt internal state
					fields[0] = "MUTATED"
				}
				_ = db.Languages()
				_ = db.IsIPv4()
				_ = db.IsIPv6()
				_ = db.BuildTime()
			}
		}()
	}

	// Concurrent writers calling Reload between different-schema files
	var reloadWg sync.WaitGroup
	for w := 0; w < 2; w++ {
		reloadWg.Add(1)
		go func(id int) {
			defer reloadWg.Done()
			for i := 0; i < 60; i++ {
				target := fileA
				if (i+id)%2 == 1 {
					target = fileB
				}
				if err := db.Reload(target); err != nil {
					reportErr(err)
					return
				}
			}
		}(w)
	}

	reloadWg.Wait()
	close(stop)
	wg.Wait()

	select {
	case err := <-errCh:
		t.Fatalf("concurrent reload error: %v", err)
	default:
	}
}

func TestRiskConcurrentReload(t *testing.T) {
	dir := t.TempDir()
	fileA := filepath.Join(dir, "risk_a.ipdb")
	fileB := filepath.Join(dir, "risk_b.ipdb")

	fields := []string{"country_code", "first_seen", "last_seen", "risk_type", "risk_score"}
	rawA := makeIPv4SingleRecordDB(t, fields, "CN\t20260101\t20260102\tRES\t15")
	rawB := makeIPv4SingleRecordDB(t, fields, "JP\t20260201\t20260202\tMOB\t65")

	if err := os.WriteFile(fileA, rawA, 0600); err != nil {
		t.Fatalf("write fileA: %v", err)
	}
	if err := os.WriteFile(fileB, rawB, 0600); err != nil {
		t.Fatalf("write fileB: %v", err)
	}

	r, err := NewRisk(fileA)
	if err != nil {
		t.Fatalf("NewRisk failed: %v", err)
	}

	var wg sync.WaitGroup
	stop := make(chan struct{})
	errCh := make(chan error, 8)

	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				info, err := r.FindV2Info("1.1.1.1")
				if err != nil {
					select {
					case errCh <- err:
					default:
					}
					return
				}
				validA := info.CountryCode == "CN" && info.RiskScore == 15 && info.RiskType == "RES"
				validB := info.CountryCode == "JP" && info.RiskScore == 65 && info.RiskType == "MOB"
				if !validA && !validB {
					select {
					case errCh <- ErrDatabaseError:
					default:
					}
					return
				}
			}
		}()
	}

	for i := 0; i < 60; i++ {
		target := fileA
		if i%2 == 1 {
			target = fileB
		}
		if err := r.Reload(target); err != nil {
			t.Fatalf("Risk.Reload failed: %v", err)
		}
	}

	close(stop)
	wg.Wait()

	select {
	case err := <-errCh:
		t.Fatalf("concurrent risk reload error: %v", err)
	default:
	}
}

func TestNewCityFromBytesDefensiveCopyAndFieldsImmutable(t *testing.T) {
	raw := makeIPv4SingleRecordDB(t, []string{"country_name", "city_name"}, "CN\tShanghai")
	city, err := NewCityFromBytes(raw)
	if err != nil {
		t.Fatalf("NewCityFromBytes failed: %v", err)
	}

	// Overwrite caller's slice completely
	for i := range raw {
		raw[i] = 0xFF
	}

	// Mutate Fields() return slice
	fields := city.Fields()
	fields[0] = "HACKED"

	m, err := city.FindMap("1.1.1.1", "CN")
	if err != nil {
		t.Fatalf("FindMap failed: %v", err)
	}
	if m["country_name"] != "CN" || m["city_name"] != "Shanghai" {
		t.Fatalf("unexpected map after external mutation: %v", m)
	}
	if city.Fields()[0] != "country_name" {
		t.Fatalf("internal Fields slice was mutated: %v", city.Fields())
	}
}
