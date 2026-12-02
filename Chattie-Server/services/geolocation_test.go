package services

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestGeoCatalogSearchAndNearestCity(t *testing.T) {
	tempDir := t.TempDir()
	cityArchivePath := filepath.Join(tempDir, "cities500.zip")
	countryInfoPath := filepath.Join(tempDir, "countryInfo.txt")

	archiveFile, err := os.Create(cityArchivePath)
	if err != nil {
		t.Fatal(err)
	}

	archive := zip.NewWriter(archiveFile)
	cityFile, err := archive.Create("cities500.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, err = cityFile.Write([]byte(
		"1\tNairobi\tNairobi\t\t-1.286389\t36.817223\tP\tPPLC\tKE\t\t30\t\t\t\t4397073\t\t\tAfrica/Nairobi\t2024-01-01\n" +
			"2\tMombasa\tMombasa\t\t-4.043477\t39.668206\tP\tPPLA\tKE\t\t02\t\t\t\t1208333\t\t\tAfrica/Nairobi\t2024-01-01\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archiveFile.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(countryInfoPath, []byte("#ISO\tISO3\tISONumeric\tfips\tCountry\nKE\tKEN\t404\tKE\tKenya\n"), 0600); err != nil {
		t.Fatal(err)
	}

	catalog, err := LoadGeoNamesCatalog(cityArchivePath, countryInfoPath)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}

	matches := catalog.SearchCities("nai", 10)
	if len(matches) != 1 || matches[0].Name != "Nairobi" || matches[0].Country != "Kenya" {
		t.Fatalf("unexpected city search results: %#v", matches)
	}

	nearest, err := catalog.NearestCity(-1.28, 36.82)
	if err != nil {
		t.Fatalf("find nearest city: %v", err)
	}
	if nearest.Name != "Nairobi" || nearest.DistanceKm > 2 {
		t.Fatalf("unexpected nearest city: %#v", nearest)
	}
}

func TestBundledGeoCatalogLoads(t *testing.T) {
	catalog, err := LoadGeoNamesCatalog(
		filepath.Join("..", "data", "geo", "cities500.zip"),
		filepath.Join("..", "data", "geo", "countryInfo.txt"),
	)
	if err != nil {
		t.Fatalf("load bundled GeoNames catalog: %v", err)
	}
	if matches := catalog.SearchCities("Nairobi", 10); len(matches) == 0 {
		t.Fatal("bundled city catalog should contain Nairobi")
	}
}

func TestDefaultLanguageForCountry(t *testing.T) {
	tests := []struct {
		countryCode string
		want        string
	}{
		{countryCode: "DE", want: "de"},
		{countryCode: "ke", want: "sw"},
		{countryCode: "CN", want: "zh-CN"},
		{countryCode: "US", want: "en"},
	}

	for _, test := range tests {
		if got := DefaultLanguageForCountry(test.countryCode); got != test.want {
			t.Errorf("DefaultLanguageForCountry(%q) = %q, want %q", test.countryCode, got, test.want)
		}
	}
}
