package party

import (
	"context"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
)

type importGeoPlace struct {
	id, parent int32
	name, iso  string
}

type importGeoCatalog struct {
	countries, provinces, cities []importGeoPlace
}

// Load reference data once per import, never create misspelled geographic names.
func loadImportGeo(ctx context.Context, tx pgx.Tx) (*importGeoCatalog, error) {
	rows, err := tx.Query(ctx, `SELECT 'country', id::int, 0, name, iso_code::text FROM geo_countries
 UNION ALL SELECT 'province', id, country_id::int, name, '' FROM geo_provinces
 UNION ALL SELECT 'city', id, province_id, name, '' FROM geo_cities`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	catalog := &importGeoCatalog{}
	for rows.Next() {
		var kind string
		var place importGeoPlace
		if err := rows.Scan(&kind, &place.id, &place.parent, &place.name, &place.iso); err != nil {
			return nil, err
		}
		switch kind {
		case "country":
			catalog.countries = append(catalog.countries, place)
		case "province":
			catalog.provinces = append(catalog.provinces, place)
		case "city":
			catalog.cities = append(catalog.cities, place)
		}
	}
	return catalog, rows.Err()
}

func geoNameKey(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '\u200c' {
			return -1
		}
		return unicode.ToLower(r)
	}, x.Normalize(name))
}

func (g *importGeoCatalog) resolve(row x.Row, in *Input) (string, error) {
	country := row.Str("country")
	if country == "" {
		country = "IR"
	}
	var matches []importGeoPlace
	for _, p := range g.countries {
		if geoNameKey(p.name) == geoNameKey(country) || strings.EqualFold(strings.TrimSpace(p.iso), country) {
			matches = append(matches, p)
		}
	}
	if len(matches) != 1 {
		return "country", bad("COUNTRY_INVALID", "کشور «"+country+"» در فهرست کشورها یافت نشد یا یکتا نیست")
	}
	countryID := int16(matches[0].id)
	in.CountryID = &countryID
	province, city := row.Str("province"), row.Str("city")
	if province != "" {
		matches = nil
		for _, p := range g.provinces {
			if p.parent == int32(countryID) && geoNameKey(p.name) == geoNameKey(province) {
				matches = append(matches, p)
			}
		}
		if len(matches) != 1 {
			return "province", bad("PROVINCE_NOT_IN_COUNTRY", "استان «"+province+"» متعلق به کشور «"+country+"» یافت نشد یا یکتا نیست")
		}
		id := matches[0].id
		in.ProvinceID = &id
	}
	if city == "" {
		return "", nil
	}
	matches = nil
	for _, p := range g.cities {
		if geoNameKey(p.name) != geoNameKey(city) {
			continue
		}
		if in.ProvinceID != nil {
			if p.parent == *in.ProvinceID {
				matches = append(matches, p)
			}
		} else {
			for _, province := range g.provinces {
				if province.id == p.parent && province.parent == int32(countryID) {
					matches = append(matches, p)
					break
				}
			}
		}
	}
	if len(matches) == 0 {
		return "city", bad("CITY_NOT_IN_PROVINCE", "شهر «"+city+"» متعلق به کشور و استان انتخاب‌شده یافت نشد")
	}
	if len(matches) > 1 {
		return "city", bad("CITY_AMBIGUOUS", "نام شهر «"+city+"» تکراری است؛ استان را نیز وارد کنید")
	}
	cityID, provinceID := matches[0].id, matches[0].parent
	in.CityID, in.ProvinceID = &cityID, &provinceID
	return "", nil
}
