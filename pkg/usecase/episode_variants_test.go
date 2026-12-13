package usecase

import (
	"reflect"
	"testing"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
)

func TestUniqueParentIDs(t *testing.T) {
	t.Parallel()
	s1, s2 := "s1", "s2"
	empty := ""
	episodes := entity.Episodes{
		{ID: "e1", SeriesID: "A", SeasonID: &s1},
		{ID: "e2", SeriesID: "A", SeasonID: &s1},
		{ID: "e3", SeriesID: "B", SeasonID: &s2},
		{ID: "e4", SeriesID: "A", SeasonID: nil},
		{ID: "e5", SeriesID: "", SeasonID: &empty},
	}
	gotSeries, gotSeasons := uniqueParentIDs(episodes)
	if want := []string{"A", "B"}; !reflect.DeepEqual(gotSeries, want) {
		t.Errorf("series = %v, want %v", gotSeries, want)
	}
	if want := []string{"s1", "s2"}; !reflect.DeepEqual(gotSeasons, want) {
		t.Errorf("seasons = %v, want %v", gotSeasons, want)
	}
}
