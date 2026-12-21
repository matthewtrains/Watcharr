// Library stats + filter options for the stats page and filter menu.

package watched

import (
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/feature/auth/authmiddleware"
	"github.com/sbondCo/Watcharr/router"
)

type statCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type statTop struct {
	Title  string  `json:"title"`
	Rating float64 `json:"rating"`
	Year   string  `json:"year"`
}

type LibraryStats struct {
	Total        int         `json:"total"`
	ByType       []statCount `json:"byType"`
	ByStatus     []statCount `json:"byStatus"`
	// Movies and shows only.
	ByYear  []statCount `json:"byYear"`
	ByGenre []statCount `json:"byGenre"`
	// Rating rounded to whole number.
	RatingDist   []statCount `json:"ratingDist"`
	AddedByMonth []statCount `json:"addedByMonth"`
	TopRated     []statTop   `json:"topRated"`
	AvgRating    float64     `json:"avgRating"`
	RatedCount   int         `json:"ratedCount"`
	// Total runtime of finished movies.
	FinishedMovieMinutes int64 `json:"finishedMovieMinutes"`
	// Movies/shows still waiting for their genres to be fetched.
	GenresMissing int `json:"genresMissing"`
}

type filterOptions struct {
	Years  []int    `json:"years"`
	Genres []string `json:"genres"`
}

const statsFrom = `FROM watcheds w
LEFT JOIN contents c ON c.id = w.content_id
LEFT JOIN games g ON g.id = w.game_id
LEFT JOIN books b ON b.id = w.book_id
WHERE w.user_id = ? AND w.deleted_at IS NULL`

func (r *Router) addStatsRoutes() {
	lib := r.br.Router.Group("/library").Use(authmiddleware.AuthRequired(r.br.Cfg))
	lib.GET("stats", r.GetLibraryStats)
	lib.GET("filter-options", r.GetFilterOptions)
}

func (r *Router) libraryStats(userId uint) (LibraryStats, error) {
	db := r.br.DB
	s := LibraryStats{
		ByType:       []statCount{},
		ByStatus:     []statCount{},
		ByYear:       []statCount{},
		ByGenre:      []statCount{},
		RatingDist:   []statCount{},
		AddedByMonth: []statCount{},
		TopRated:     []statTop{},
	}
	run := func(sel, tail string, dest any) error {
		return db.Raw("SELECT "+sel+" "+statsFrom+" "+tail, userId).Scan(dest).Error
	}

	var one struct{ N int }
	if err := run("COUNT(*) AS n", "", &one); err != nil {
		return s, err
	}
	s.Total = one.N

	typeExpr := `COALESCE(CASE WHEN w.game_id IS NOT NULL THEN 'game' WHEN w.book_id IS NOT NULL THEN 'book' ELSE c.type END, 'unknown')`
	if err := run(typeExpr+" AS label, COUNT(*) AS count", "GROUP BY label ORDER BY count DESC", &s.ByType); err != nil {
		return s, err
	}
	if err := run("w.status AS label, COUNT(*) AS count", "GROUP BY w.status ORDER BY count DESC", &s.ByStatus); err != nil {
		return s, err
	}
	if err := run(
		"substr(c.release_date, 1, 4) AS label, COUNT(*) AS count",
		"AND c.release_date IS NOT NULL AND substr(c.release_date, 1, 4) > '1800' GROUP BY label ORDER BY label",
		&s.ByYear,
	); err != nil {
		return s, err
	}
	if err := run(
		"CAST(CAST(ROUND(w.rating) AS INTEGER) AS TEXT) AS label, COUNT(*) AS count",
		"AND w.rating > 0 GROUP BY label ORDER BY CAST(label AS INTEGER)",
		&s.RatingDist,
	); err != nil {
		return s, err
	}
	if err := run("substr(w.created_at, 1, 7) AS label, COUNT(*) AS count", "GROUP BY label ORDER BY label", &s.AddedByMonth); err != nil {
		return s, err
	}

	var av struct {
		Avg float64
		N   int
	}
	if err := run("COALESCE(AVG(w.rating), 0) AS avg, COUNT(*) AS n", "AND w.rating > 0", &av); err != nil {
		return s, err
	}
	s.AvgRating = av.Avg
	s.RatedCount = av.N

	var rt struct{ N int64 }
	if err := run("COALESCE(SUM(c.runtime), 0) AS n", "AND c.type = 'movie' AND w.status = 'FINISHED'", &rt); err != nil {
		return s, err
	}
	s.FinishedMovieMinutes = rt.N

	if err := run(
		"COALESCE(c.title, g.name, b.title, '') AS title, w.rating AS rating, COALESCE(substr(c.release_date, 1, 4), '') AS year",
		"AND w.rating > 0 ORDER BY w.rating DESC, w.updated_at DESC LIMIT 10",
		&s.TopRated,
	); err != nil {
		return s, err
	}

	// Genres are stored as a comma separated string, so count them here.
	var gr []struct{ Genres string }
	if err := run("COALESCE(c.genres, '') AS genres", "AND c.type IN ('movie', 'tv')", &gr); err != nil {
		return s, err
	}
	counts := map[string]int{}
	for _, row := range gr {
		if row.Genres == "" {
			s.GenresMissing++
			continue
		}
		for _, n := range strings.Split(strings.Trim(row.Genres, ","), ",") {
			n = strings.TrimSpace(n)
			if n != "" {
				counts[n]++
			}
		}
	}
	for n, c := range counts {
		s.ByGenre = append(s.ByGenre, statCount{Label: n, Count: c})
	}
	sort.Slice(s.ByGenre, func(i, j int) bool {
		if s.ByGenre[i].Count != s.ByGenre[j].Count {
			return s.ByGenre[i].Count > s.ByGenre[j].Count
		}
		return s.ByGenre[i].Label < s.ByGenre[j].Label
	})
	return s, nil
}

// GET /library/stats
func (r *Router) GetLibraryStats(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	s, err := r.libraryStats(userId)
	if err != nil {
		slog.Error("GetLibraryStats: Failed!", "error", err)
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: "failed to get stats"})
		return
	}
	c.JSON(http.StatusOK, s)
}

// GET /library/filter-options
// Years and genres that exist in the users list, for the filter menu.
func (r *Router) GetFilterOptions(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	s, err := r.libraryStats(userId)
	if err != nil {
		slog.Error("GetFilterOptions: Failed!", "error", err)
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: "failed to get filter options"})
		return
	}
	o := filterOptions{Years: []int{}, Genres: []string{}}
	for _, y := range s.ByYear {
		if n, err := strconv.Atoi(y.Label); err == nil {
			o.Years = append(o.Years, n)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(o.Years)))
	for _, g := range s.ByGenre {
		o.Genres = append(o.Genres, g.Label)
	}
	sort.Strings(o.Genres)
	c.JSON(http.StatusOK, o)
}
