package services

import (
	"archive/zip"
	"bufio"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

type GeoCity struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Region      string  `json:"region,omitempty"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Population  int64   `json:"population,omitempty"`
	DistanceKm  float64 `json:"distance_km,omitempty"`
}

type GeoCatalog struct {
	cities []GeoCity
}

func DefaultLanguageForCountry(countryCode string) string {
	switch strings.ToUpper(strings.TrimSpace(countryCode)) {
	case "ES":
		return "es"
	case "FR":
		return "fr"
	case "DE", "AT":
		return "de"
	case "BR", "PT":
		return "pt"
	case "JP":
		return "ja"
	case "KE", "TZ":
		return "sw"
	case "IN":
		return "hi"
	case "CN":
		return "zh-CN"
	default:
		return "en"
	}
}

func LoadGeoNamesCatalog(cityArchivePath, countryInfoPath string) (*GeoCatalog, error) {
	countries, err := loadGeoNamesCountries(countryInfoPath)
	if err != nil {
		return nil, err
	}

	archive, err := zip.OpenReader(cityArchivePath)
	if err != nil {
		return nil, fmt.Errorf("open GeoNames city archive: %w", err)
	}
	defer archive.Close()

	var cityFile *zip.File
	for _, file := range archive.File {
		if strings.EqualFold(file.Name, "cities500.txt") {
			cityFile = file
			break
		}
	}
	if cityFile == nil {
		return nil, fmt.Errorf("GeoNames archive does not contain cities500.txt")
	}

	reader, err := cityFile.Open()
	if err != nil {
		return nil, fmt.Errorf("open GeoNames city data: %w", err)
	}
	defer reader.Close()

	catalog := &GeoCatalog{}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) < 19 {
			return nil, fmt.Errorf("invalid GeoNames city row %d: expected at least 19 columns", lineNumber)
		}

		id, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid GeoNames city id on row %d: %w", lineNumber, err)
		}
		latitude, err := strconv.ParseFloat(fields[4], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid GeoNames latitude on row %d: %w", lineNumber, err)
		}
		longitude, err := strconv.ParseFloat(fields[5], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid GeoNames longitude on row %d: %w", lineNumber, err)
		}
		population, err := strconv.ParseInt(fields[14], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid GeoNames population on row %d: %w", lineNumber, err)
		}

		countryCode := strings.ToUpper(fields[8])
		country, ok := countries[countryCode]
		if !ok {
			return nil, fmt.Errorf("unknown GeoNames country code %q on row %d", countryCode, lineNumber)
		}
		catalog.cities = append(catalog.cities, GeoCity{
			ID:          id,
			Name:        fields[1],
			Region:      fields[10],
			Country:     country,
			CountryCode: countryCode,
			Latitude:    latitude,
			Longitude:   longitude,
			Population:  population,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read GeoNames city data: %w", err)
	}
	if len(catalog.cities) == 0 {
		return nil, fmt.Errorf("GeoNames city archive contains no cities")
	}
	return catalog, nil
}

func loadGeoNamesCountries(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open GeoNames country data: %w", err)
	}
	defer file.Close()

	countries := make(map[string]string)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 5 {
			return nil, fmt.Errorf("invalid GeoNames country row: expected at least 5 columns")
		}
		countries[strings.ToUpper(fields[0])] = fields[4]
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read GeoNames country data: %w", err)
	}
	if len(countries) == 0 {
		return nil, fmt.Errorf("GeoNames country data contains no countries")
	}
	return countries, nil
}

func (catalog *GeoCatalog) SearchCities(query string, limit int) []GeoCity {
	if catalog == nil {
		return nil
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" || limit <= 0 {
		return []GeoCity{}
	}

	matches := make([]GeoCity, 0, limit)
	for _, city := range catalog.cities {
		if strings.Contains(strings.ToLower(city.Name), query) {
			matches = append(matches, city)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].Population > matches[j].Population
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	return matches
}

func (catalog *GeoCatalog) NearestCity(latitude, longitude float64) (GeoCity, error) {
	if catalog == nil || len(catalog.cities) == 0 {
		return GeoCity{}, fmt.Errorf("GeoNames city catalog is unavailable")
	}

	nearest := catalog.cities[0]
	nearestDistance := distanceKm(latitude, longitude, nearest.Latitude, nearest.Longitude)
	for _, city := range catalog.cities[1:] {
		distance := distanceKm(latitude, longitude, city.Latitude, city.Longitude)
		if distance < nearestDistance {
			nearest = city
			nearestDistance = distance
		}
	}
	nearest.DistanceKm = nearestDistance
	return nearest, nil
}

func distanceKm(latitudeA, longitudeA, latitudeB, longitudeB float64) float64 {
	const earthRadiusKm = 6371.0088
	radians := func(degrees float64) float64 { return degrees * (3.141592653589793 / 180) }
	latA := radians(latitudeA)
	latB := radians(latitudeB)
	latDelta := latB - latA
	longitudeDelta := radians(longitudeB - longitudeA)
	a := math.Sin(latDelta/2)*math.Sin(latDelta/2) +
		math.Cos(latA)*math.Cos(latB)*math.Sin(longitudeDelta/2)*math.Sin(longitudeDelta/2)
	if a > 1 {
		a = 1
	}
	return earthRadiusKm * 2 * math.Asin(math.Sqrt(a))
}
