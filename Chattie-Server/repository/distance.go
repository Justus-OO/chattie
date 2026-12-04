package repository

import "fmt"

func haversineDistanceSQL(latitude1, longitude1, latitude2, longitude2 string) string {
	return fmt.Sprintf(`(2 * 6371 * ASIN(SQRT(LEAST(1.0, GREATEST(0.0,
		POWER(SIN(RADIANS((%s - %s) / 2.0)), 2) +
		COS(RADIANS(%s)) * COS(RADIANS(%s)) *
		POWER(SIN(RADIANS((%s - %s) / 2.0)), 2)
	)))))`, latitude2, latitude1, latitude1, latitude2, longitude2, longitude1)
}
