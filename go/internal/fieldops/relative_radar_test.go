package fieldops

import (
	"math"
	"testing"
)

func TestRelativeRadarPreservesDistanceWithoutSurfaceCoordinates(t *testing.T) {
	player := Position{Latitude: 84.3, Longitude: 179.9, Radius: 2000000}
	sample := Position{Latitude: 84.295, Longitude: -179.99, Radius: player.Radius}
	points, ok := RelativeRadarPositions(player, []Position{sample, player})
	if !ok || len(points) != 2 || points[0][0] == sample.Latitude || points[0][1] == sample.Longitude {
		t.Fatalf("radar did not return a synthetic position: %v", points)
	}
	projectedPlayer := Position{Latitude: 1, Radius: player.Radius}
	projectedSample := Position{Latitude: points[0][0], Longitude: points[0][1], Radius: player.Radius}
	actual, _ := SurfaceDistance(player, sample)
	got, _ := SurfaceDistance(projectedPlayer, projectedSample)
	if math.Abs(got-actual) > 0.01 || math.Abs(points[1][0]-1) > 1e-8 || points[1][1] != 0 {
		t.Fatalf("radar geometry changed: %.3f m vs %.3f m, points %v", actual, got, points)
	}
}
