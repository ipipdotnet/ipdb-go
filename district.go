package ipdb

import (
	"reflect"
	"time"
)

type DistrictInfo struct {
	CountryName	string	`json:"country_name"`
	RegionName string 	`json:"region_name"`
	CityName string 	`json:"city_name"`
	DistrictName string `json:"district_name"`
	ChinaAdminCode string `json:"china_admin_code"`
	CoveringRadius string `json:"covering_radius"`
	Latitude     string `json:"latitude"`
	Longitude    string `json:"longitude"`
}

type District struct {
	reader atomicReader
}

func NewDistrict(name string) (*District, error) {

	r, e := newReader(name, &DistrictInfo{})
	if e != nil {
		return nil, e
	}

	db := &District{}
	db.reader.store(r)
	return db, nil
}

func (db *District) Reload(name string) error {
	return db.reader.reload(name, &DistrictInfo{})
}

func (db *District) Find(addr, language string) ([]string, error) {
	return db.reader.load().find1(addr, language)
}

func (db *District) FindMap(addr, language string) (map[string]string, error) {
	return db.reader.load().FindMap(addr, language)
}

func (db *District) FindInfo(addr, language string) (*DistrictInfo, error) {
	r := db.reader.load()
	data, err := r.FindMap(addr, language)
	if err != nil {
		return nil, err
	}

	info := &DistrictInfo{}
	sv := reflect.ValueOf(info).Elem()

	for k, v := range data {
		sfv := sv.FieldByName(r.refType[k])

		if !sfv.IsValid() {
			continue
		}
		if !sfv.CanSet() {
			continue
		}

		sft := sfv.Type()
		fv := reflect.ValueOf(v)
		if sft == fv.Type() {
			sfv.Set(fv)
		}
	}

	return info, nil
}

func (db *District) IsIPv4() bool {
	return db.reader.load().IsIPv4Support()
}

func (db *District) IsIPv6() bool {
	return db.reader.load().IsIPv6Support()
}

func (db *District) Languages() []string {
	return db.reader.load().Languages()
}

func (db *District) Fields() []string {
	return db.reader.load().Fields()
}

func (db *District) BuildTime() time.Time {
	return db.reader.load().Build()
}