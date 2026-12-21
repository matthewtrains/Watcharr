package content

import (
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/media/tmdb"
)

const (
	// How many titles get their genres fetched per run.
	genreBackfillBatch = 5
	// How often a backfill run happens.
	genreBackfillEvery = time.Hour
	// Delay before first run after startup.
	genreBackfillFirstDelay = time.Minute
)

// Genre names -> db format (wrapped in commas so we can match whole names
// with LIKE '%,Name,%').
func genreString(names []string) string {
	return "," + strings.Join(names, ",") + ","
}

// Starts a goroutine that slowly fills in missing genres for cached content,
// a few titles per hour, so we never hammer TMDB.
// Content that is opened in the UI gets genres saved right away too.
func (s *Service) StartGenreBackfill() {
	go func() {
		time.Sleep(genreBackfillFirstDelay)
		s.BackfillGenres(genreBackfillBatch)
		t := time.NewTicker(genreBackfillEvery)
		defer t.Stop()
		for range t.C {
			s.BackfillGenres(genreBackfillBatch)
		}
	}()
}

// Fetch and save genres for up to `limit` content rows that are missing them.
func (s *Service) BackfillGenres(limit int) {
	var rows []entity.Content
	err := s.db.
		Where("(genres IS NULL OR genres = '') AND type IN ?",
			[]entity.ContentType{entity.MOVIE, entity.SHOW}).
		// Random so a title that keeps failing can't block the rest.
		Order("RANDOM()").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		slog.Error("BackfillGenres: Failed to query content.", "error", err)
		return
	}
	if len(rows) == 0 {
		slog.Debug("BackfillGenres: Nothing to backfill.")
		return
	}
	slog.Info("BackfillGenres: Running.", "count", len(rows))
	for _, c := range rows {
		id := strconv.Itoa(c.TmdbID)
		var names []string
		switch c.Type {
		case entity.MOVIE:
			resp, err := s.tmdb.MovieDetails(tmdb.MovieDetailsOptions{
				ID:             id,
				DontRunDBCache: true,
			})
			if err != nil {
				slog.Error("BackfillGenres: MovieDetails failed.", "tmdbId", id, "error", err)
				continue
			}
			for _, g := range resp.Genres {
				names = append(names, g.Name)
			}
		case entity.SHOW:
			resp, err := s.tmdb.ShowDetails(tmdb.ShowDetailsOptions{
				ID:             id,
				DontRunDBCache: true,
			})
			if err != nil {
				slog.Error("BackfillGenres: ShowDetails failed.", "tmdbId", id, "error", err)
				continue
			}
			for _, g := range resp.Genres {
				names = append(names, g.Name)
			}
		default:
			continue
		}
		res := s.db.Model(&entity.Content{}).
			Where("id = ?", c.ID).
			Update("genres", genreString(names))
		if res.Error != nil {
			slog.Error("BackfillGenres: Failed to save genres.", "id", c.ID, "error", res.Error)
		}
	}
}
