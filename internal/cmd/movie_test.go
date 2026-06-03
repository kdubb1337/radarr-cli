package cmd

import (
	"errors"
	"testing"

	"github.com/kdubb1337/radarr-cli/internal/api"
)

func TestParseTargetToken(t *testing.T) {
	cases := []struct {
		in       string
		wantTerm string
		wantTMDB int
	}{
		{"tmdb:693134", "tmdb:693134", 693134},
		{"  tmdb:872585 ", "tmdb:872585", 872585},
		{"Dune", "Dune", 0},
		{"tmdb:notanumber", "tmdb:notanumber", 0},
		{"imdb:tt1234567", "imdb:tt1234567", 0},
	}
	for _, c := range cases {
		got := parseTargetToken(c.in)
		if got.term != c.wantTerm || got.tmdbID != c.wantTMDB {
			t.Errorf("parseTargetToken(%q) = {%q,%d}, want {%q,%d}",
				c.in, got.term, got.tmdbID, c.wantTerm, c.wantTMDB)
		}
	}
}

func TestPickLookupResult(t *testing.T) {
	dune1984 := api.Movie{Title: "Dune", Year: 1984, TmdbID: 841}
	dune2021 := api.Movie{Title: "Dune", Year: 2021, TmdbID: 438631}
	duneTwo := api.Movie{Title: "Dune: Part Two", Year: 2024, TmdbID: 693134}

	t.Run("empty fails not-found(3)", func(t *testing.T) {
		_, err := pickLookupResult(nil, 0, "nope")
		assertExit(t, err, 3)
	})

	t.Run("exact tmdb id wins", func(t *testing.T) {
		idx, err := pickLookupResult([]api.Movie{dune1984, dune2021}, 438631, "")
		if err != nil || idx != 1 {
			t.Fatalf("idx=%d err=%v, want idx=1 nil", idx, err)
		}
	})

	t.Run("tmdb id not in results fails not-found(3)", func(t *testing.T) {
		_, err := pickLookupResult([]api.Movie{dune1984}, 999, "")
		assertExit(t, err, 3)
	})

	t.Run("single result is taken", func(t *testing.T) {
		idx, err := pickLookupResult([]api.Movie{duneTwo}, 0, "dune part two")
		if err != nil || idx != 0 {
			t.Fatalf("idx=%d err=%v, want idx=0 nil", idx, err)
		}
	})

	t.Run("ambiguous same-name fails closed(2) instead of grabbing oldest", func(t *testing.T) {
		_, err := pickLookupResult([]api.Movie{dune1984, dune2021}, 0, "Dune")
		assertExit(t, err, 2)
	})

	t.Run("unique exact title among several is taken", func(t *testing.T) {
		idx, err := pickLookupResult([]api.Movie{
			{Title: "Dune: Part Two", TmdbID: 1},
			dune2021,
		}, 0, "dune")
		if err != nil || idx != 1 {
			t.Fatalf("idx=%d err=%v, want idx=1 nil", idx, err)
		}
	})
}

// assertExit checks that err carries the expected exit code.
func assertExit(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with exit %d, got nil", want)
	}
	var ec interface{ ExitCode() int }
	if !errors.As(err, &ec) {
		t.Fatalf("error %v does not carry an exit code", err)
	}
	if ec.ExitCode() != want {
		t.Fatalf("exit code = %d, want %d", ec.ExitCode(), want)
	}
}
