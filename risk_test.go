package ipdb

import (
	"encoding/binary"
	"encoding/json"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

func buildRiskV2TestIPDB(t *testing.T, ipVersion uint16, nodes [][2]uint32, records []string) ([]byte, []uint32) {
	t.Helper()

	nodeCount := len(nodes)
	dataSection := make([]byte, 16) // 16-byte zero separator
	ptrs := make([]uint32, len(records))
	for i, rec := range records {
		ptrs[i] = uint32(nodeCount + len(dataSection))
		entry := make([]byte, 2+len(rec))
		binary.BigEndian.PutUint16(entry[0:2], uint16(len(rec)))
		copy(entry[2:], rec)
		dataSection = append(dataSection, entry...)
	}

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
		Fields:    []string{"country_code", "first_seen", "last_seen", "risk_type", "risk_score"},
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
	return out, ptrs
}

func TestNewRisk(t *testing.T) {
	r, e := NewRisk("c:/work/ipdb/v6risk.ipdb")
	if e != nil {
		t.Fatal(e)
	}
	info, e := r.FindInfo("2001:240:2a3b:700::")
	if e == nil {
		t.Log(info)
	}

	_, e = r.FindInfo("2001:240:2a3b:7100::")
	if e != nil {
		t.Log(e)
	}
}

func TestRiskFindV2Info(t *testing.T) {
	records := []string{
		"CN\t2024-01-01\t2024-06-01\tproxy\t85",
		"US\t2024-02-01\t2024-02-02\tscanner\t",
		"JP\t2024-03-01\t2024-03-02\tbot\tbad_score",
	}

	// Build tree with 96-bit ::ffff:0:0/96 prefix -> node 96 (v4offset):
	// 0.0.0.0/2 (00)   -> records[0] (valid score 85)
	// 64.0.0.0/2 (01)  -> records[1] (empty score -> 0)
	// 128.0.0.0/2 (10) -> records[2] (invalid score -> error)
	// 192.0.0.0/2 (11) -> nodeCount  (not found -> ErrDataNotExists)
	const nodeCount = 99
	// First compute data pointers using a placeholder tree of size nodeCount.
	nodes := make([][2]uint32, nodeCount)
	_, ptrs := buildRiskV2TestIPDB(t, IPv4, nodes, records)

	for i := 0; i < 96; i++ {
		if i < 80 {
			nodes[i] = [2]uint32{uint32(i + 1), nodeCount}
		} else {
			nodes[i] = [2]uint32{nodeCount, uint32(i + 1)}
		}
	}
	nodes[96] = [2]uint32{97, 98}
	nodes[97] = [2]uint32{ptrs[0], ptrs[1]}
	nodes[98] = [2]uint32{ptrs[2], nodeCount}

	raw, _ := buildRiskV2TestIPDB(t, IPv4, nodes, records)

	tmpDir, err := ioutil.TempDir("", "ipdb-riskv2-test-")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "riskv2.ipdb")
	if err := ioutil.WriteFile(dbPath, raw, 0600); err != nil {
		t.Fatalf("write temp ipdb: %v", err)
	}

	r, err := NewRisk(dbPath)
	if err != nil {
		t.Fatalf("NewRisk failed: %v", err)
	}

	// 1. Valid hit with all 5 fields populated
	info, err := r.FindV2Info("1.1.1.1")
	if err != nil {
		t.Fatalf("FindV2Info(1.1.1.1) unexpected err: %v", err)
	}
	want := RiskV2Info{
		CountryCode: "CN",
		FirstSeen:   "2024-01-01",
		LastSeen:    "2024-06-01",
		RiskType:    "proxy",
		RiskScore:   85,
	}
	if *info != want {
		t.Fatalf("FindV2Info(1.1.1.1) = %+v, want %+v", *info, want)
	}

	// Verify JSON tags match expected field names
	jb, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	wantJSON := `{"country_code":"CN","first_seen":"2024-01-01","last_seen":"2024-06-01","risk_type":"proxy","risk_score":85}`
	if string(jb) != wantJSON {
		t.Fatalf("json = %s, want %s", string(jb), wantJSON)
	}

	// 2. Empty risk_score defaults to 0 without error
	info, err = r.FindV2Info("64.1.1.1")
	if err != nil {
		t.Fatalf("FindV2Info(64.1.1.1) unexpected err: %v", err)
	}
	if info.CountryCode != "US" || info.RiskType != "scanner" || info.RiskScore != 0 {
		t.Fatalf("FindV2Info(64.1.1.1) = %+v", *info)
	}

	// 3. Malformed risk_score returns error instead of silent 0
	info, err = r.FindV2Info("128.1.1.1")
	if err == nil || info != nil {
		t.Fatalf("FindV2Info(128.1.1.1) expected nil, error; got info=%+v err=%v", info, err)
	}

	// 4. Missing IP returns nil, ErrDataNotExists
	info, err = r.FindV2Info("192.168.1.1")
	if err != ErrDataNotExists || info != nil {
		t.Fatalf("FindV2Info(192.168.1.1) expected nil, ErrDataNotExists; got info=%+v err=%v", info, err)
	}

	// 5. Invalid IP format returns nil, ErrIPFormat
	info, err = r.FindV2Info("not-an-ip")
	if err != ErrIPFormat || info != nil {
		t.Fatalf("FindV2Info(not-an-ip) expected nil, ErrIPFormat; got info=%+v err=%v", info, err)
	}
}
