package ipdb

import (
	"reflect"
	"time"
)

type IDCInfo struct {
	CountryName	string	`json:"country_name"`
	RegionName string 	`json:"region_name"`
	CityName string 	`json:"city_name"`
	OwnerDomain string 	`json:"owner_domain"`
	IspDomain string 	`json:"isp_domain"`
	IDC string 			`json:"idc"`
}

type IDC struct {
	reader atomicReader
}

func NewIDC(name string) (*IDC, error) {

	r, e := newReader(name, &IDCInfo{})
	if e != nil {
		return nil, e
	}

	db := &IDC{}
	db.reader.store(r)
	return db, nil
}

func (db *IDC) Reload(name string) error {
	return db.reader.reload(name, &IDCInfo{})
}

func (db *IDC) Find(addr, language string) ([]string, error) {
	return db.reader.load().find1(addr, language)
}

func (db *IDC) FindMap(addr, language string) (map[string]string, error) {
	return db.reader.load().FindMap(addr, language)
}

func (db *IDC) FindInfo(addr, language string) (*IDCInfo, error) {
	r := db.reader.load()
	data, err := r.FindMap(addr, language)
	if err != nil {
		return nil, err
	}

	info := &IDCInfo{}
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

func (db *IDC) IsIPv4() bool {
	return db.reader.load().IsIPv4Support()
}

func (db *IDC) IsIPv6() bool {
	return db.reader.load().IsIPv6Support()
}

func (db *IDC) Languages() []string {
	return db.reader.load().Languages()
}

func (db *IDC) Fields() []string {
	return db.reader.load().Fields()
}

func (db *IDC) BuildTime() time.Time {
	return db.reader.load().Build()
}