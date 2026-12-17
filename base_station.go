package ipdb

import (
	"reflect"
	"time"
)

type BaseStationInfo struct {
	CountryName	string	`json:"country_name"`
	RegionName string 	`json:"region_name"`
	CityName string 	`json:"city_name"`
	OwnerDomain string 	`json:"owner_domain"`
	IspDomain string 	`json:"isp_domain"`
	BaseStation string 	`json:"base_station"`
}

type BaseStation struct {
	reader atomicReader
}

func NewBaseStation(name string) (*BaseStation, error) {

	r, e := newReader(name, &BaseStationInfo{})
	if e != nil {
		return nil, e
	}

	db := &BaseStation{}
	db.reader.store(r)
	return db, nil
}

func (db *BaseStation) Reload(name string) error {
	return db.reader.reload(name, &BaseStationInfo{})
}

func (db *BaseStation) Find(addr, language string) ([]string, error) {
	return db.reader.load().find1(addr, language)
}

func (db *BaseStation) FindMap(addr, language string) (map[string]string, error) {
	return db.reader.load().FindMap(addr, language)
}

func (db *BaseStation) FindInfo(addr, language string) (*BaseStationInfo, error) {
	r := db.reader.load()
	data, err := r.FindMap(addr, language)
	if err != nil {
		return nil, err
	}

	info := &BaseStationInfo{}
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

func (db *BaseStation) IsIPv4() bool {
	return db.reader.load().IsIPv4Support()
}

func (db *BaseStation) IsIPv6() bool {
	return db.reader.load().IsIPv6Support()
}

func (db *BaseStation) Languages() []string {
	return db.reader.load().Languages()
}

func (db *BaseStation) Fields() []string {
	return db.reader.load().Fields()
}

func (db *BaseStation) BuildTime() time.Time {
	return db.reader.load().Build()
}