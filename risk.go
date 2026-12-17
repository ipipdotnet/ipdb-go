package ipdb

import "strconv"

type RiskInfo struct {
	Score       int
	Behavior    string
	CountryCode string
}

type RiskV2Info struct {
	CountryCode string `json:"country_code"`
	FirstSeen   string `json:"first_seen"`
	LastSeen    string `json:"last_seen"`
	RiskType    string `json:"risk_type"`
	RiskScore   int    `json:"risk_score"`
}

type Risk struct {
	reader atomicReader
}

func NewRisk(fn string) (*Risk, error) {
	r, e := newReader(fn, &RiskInfo{})
	if e != nil {
		return nil, e
	}
	db := &Risk{}
	db.reader.store(r)
	return db, nil
}

func (r *Risk) Reload(fn string) error {
	return r.reader.reload(fn, &RiskInfo{})
}

func (r *Risk) FindInfo(addr string) (*RiskInfo, error) {
	info := &RiskInfo{}

	m, e := r.reader.load().FindMap(addr, "CN")
	if e != nil {
		return info, e
	}

	if v, ok := m["score"]; ok {
		info.Score, _ = strconv.Atoi(v)
	}
	if v, ok := m["behavior"]; ok {
		info.Behavior = v
	}
	if v, ok := m["country_code"]; ok {
		info.CountryCode = v
	}

	return info, nil
}

func (r *Risk) FindV2Info(addr string) (*RiskV2Info, error) {
	m, e := r.reader.load().FindMap(addr, "CN")
	if e != nil {
		return nil, e
	}

	info := &RiskV2Info{}
	if v, ok := m["country_code"]; ok {
		info.CountryCode = v
	}
	if v, ok := m["first_seen"]; ok {
		info.FirstSeen = v
	}
	if v, ok := m["last_seen"]; ok {
		info.LastSeen = v
	}
	if v, ok := m["risk_type"]; ok {
		info.RiskType = v
	}
	if v, ok := m["risk_score"]; ok && v != "" {
		score, err := strconv.Atoi(v)
		if err != nil {
			return nil, err
		}
		info.RiskScore = score
	}

	return info, nil
}
