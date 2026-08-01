package lotto

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParseSanookFixture(t *testing.T) {
	page, err := os.ReadFile("testdata/sanook_home_20260801.html")
	if err != nil {
		t.Fatal(err)
	}
	res, err := ParseSanook(page)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture page contains six draw articles; only the newest counts.
	if res.DrawDate != "2026-07-16" {
		t.Errorf("DrawDate = %s, want 2026-07-16 (first article only)", res.DrawDate)
	}
	if res.Status != StatusPreliminary || res.Source != SourceSanook {
		t.Errorf("status/source = %s/%s", res.Status, res.Source)
	}
	// Label-anchored assignment: on this page back3 numbers appear in a
	// different order than GLO reports them — buckets must follow labels.
	want := map[string][]string{
		"first":  {"639214"},
		"front3": {"683", "709"},
		"back3":  {"746", "427"},
		"last2":  {"71"},
	}
	for key, nums := range want {
		if got := res.Prizes[key].Numbers; !reflect.DeepEqual(got, nums) {
			t.Errorf("%s = %v, want %v", key, got, nums)
		}
	}
	if len(res.Prizes) != len(want) {
		t.Errorf("got %d categories, want %d", len(res.Prizes), len(want))
	}
	if res.Prizes["first"].Amount != 6000000 {
		t.Errorf("first amount = %d (default expected)", res.Prizes["first"].Amount)
	}
	if !strings.Contains(res.DrawDateThai, "16 กรกฎาคม 2569") {
		t.Errorf("DrawDateThai = %q", res.DrawDateThai)
	}
}

func TestParseSanookBrokenMarkup(t *testing.T) {
	page, err := os.ReadFile("testdata/sanook_home_broken.html")
	if err != nil {
		t.Fatal(err)
	}
	_, err = ParseSanook(page)
	if !errors.Is(err, ErrSanookParse) {
		t.Errorf("err = %v, want ErrSanookParse", err)
	}
}

func TestParseSanookSkipsIncompleteFirstArticle(t *testing.T) {
	// A pending draw rendered as an empty article must be skipped in favor of
	// the next complete one.
	page := `<html><body>
	<article class="lotto-check__article">
	  <time datetime="2026-08-01 13:00"></time>
	  <p><small class="lotto-check__item">รางวัลที่ 1</small></p>
	</article>
	<article class="lotto-check__article">
	  <time datetime="2026-07-16 13:00"></time>
	  <p><small class="lotto-check__item">รางวัลที่ 1</small><b class="lotto__number">639214</b></p>
	  <p><small class="lotto-check__item">เลขหน้า 3 ตัว</small><b class="lotto__number">683</b><b class="lotto__number">709</b></p>
	  <p><small class="lotto-check__item">เลขท้าย 3 ตัว</small><b class="lotto__number">746</b><b class="lotto__number">427</b></p>
	  <p><small class="lotto-check__item">เลขท้าย 2 ตัว</small><b class="lotto__number">71</b></p>
	</article>
	</body></html>`
	res, err := ParseSanook([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if res.DrawDate != "2026-07-16" {
		t.Errorf("DrawDate = %s, want 2026-07-16", res.DrawDate)
	}
}

func TestParseSanookNoArticles(t *testing.T) {
	_, err := ParseSanook([]byte("<html><body><p>nothing</p></body></html>"))
	if !errors.Is(err, ErrSanookParse) {
		t.Errorf("err = %v, want ErrSanookParse", err)
	}
}
