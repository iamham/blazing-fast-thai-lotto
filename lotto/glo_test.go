package lotto

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"
)

func gloServer(t *testing.T, fixture string) *httptest.Server {
	t.Helper()
	body, err := os.ReadFile("testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
}

func TestGLOLatestFromFixture(t *testing.T) {
	srv := gloServer(t, "glo_latest_20260716.json")
	defer srv.Close()

	res, err := (&GLOClient{BaseURL: srv.URL}).Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.DrawDate != "2026-07-16" {
		t.Errorf("DrawDate = %s, want 2026-07-16", res.DrawDate)
	}
	if res.Status != StatusOfficial || res.Source != SourceGLO {
		t.Errorf("status/source = %s/%s", res.Status, res.Source)
	}
	if len(res.Prizes) != 9 {
		t.Errorf("got %d prize categories, want 9", len(res.Prizes))
	}
	if got := res.Prizes["first"].Numbers; !reflect.DeepEqual(got, []string{"639214"}) {
		t.Errorf("first = %v", got)
	}
	if got := res.Prizes["near1"].Numbers; !reflect.DeepEqual(got, []string{"639213", "639215"}) {
		t.Errorf("near1 (sorted by round) = %v", got)
	}
	if got := res.Prizes["first"].Amount; got != 6000000 {
		t.Errorf("first amount = %d", got)
	}
	if got := len(res.Prizes["fifth"].Numbers); got != 100 {
		t.Errorf("fifth count = %d, want 100", got)
	}
	if res.DrawDateThai != "งวดวันที่ 16 กรกฎาคม 2569" {
		t.Errorf("DrawDateThai = %q", res.DrawDateThai)
	}
}

func TestGLODrawSendsZeroPaddedBody(t *testing.T) {
	var gotBody map[string]string
	fixture, err := os.ReadFile("testdata/glo_checking_20260716.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &gotBody)
		w.Write(fixture)
	}))
	defer srv.Close()

	date := time.Date(2026, 7, 16, 0, 0, 0, 0, bangkok)
	res, err := (&GLOClient{BaseURL: srv.URL}).Draw(context.Background(), date)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"date": "16", "month": "07", "year": "2026"}
	if !reflect.DeepEqual(gotBody, want) {
		t.Errorf("request body = %v, want %v", gotBody, want)
	}
	if res.Prizes["first"].Numbers[0] != "639214" {
		t.Errorf("first = %v", res.Prizes["first"].Numbers)
	}
}

func TestGLODrawListFromFixture(t *testing.T) {
	var gotBody map[string]int
	fixture, err := os.ReadFile("testdata/glo_bypage_1.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &gotBody)
		w.Write(fixture)
	}))
	defer srv.Close()

	list, err := (&GLOClient{BaseURL: srv.URL}).DrawList(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if gotBody["page"] != 1 {
		t.Errorf("request body = %v, want page=1", gotBody)
	}
	if list.Total != 391 || list.PageSize != 12 || list.Pages != 33 {
		t.Errorf("total/pageSize/pages = %d/%d/%d, want 391/12/33", list.Total, list.PageSize, list.Pages)
	}
	if len(list.Draws) != 12 {
		t.Fatalf("got %d draws, want 12", len(list.Draws))
	}
	newest := list.Draws[0]
	if newest.DrawDate != "2026-07-16" || newest.DrawDateThai != "งวดวันที่ 16 กรกฎาคม 2569" {
		t.Errorf("newest = %s / %s", newest.DrawDate, newest.DrawDateThai)
	}
	if !reflect.DeepEqual(newest.First, []string{"639214"}) {
		t.Errorf("first = %v", newest.First)
	}
	// GLO key mapping: last3f -> front3, last3b -> back3 (order as GLO sends it).
	if !reflect.DeepEqual(newest.Front3, []string{"709", "683"}) {
		t.Errorf("front3 = %v", newest.Front3)
	}
	if !reflect.DeepEqual(newest.Back3, []string{"746", "427"}) {
		t.Errorf("back3 = %v", newest.Back3)
	}
	if list.Draws[11].DrawDate != "2026-02-01" {
		t.Errorf("oldest on page = %s, want 2026-02-01", list.Draws[11].DrawDate)
	}
}

func TestGLODrawListPageBeyondArchive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"statusCode":200,"status":true,"response":null}`)
	}))
	defer srv.Close()

	_, err := (&GLOClient{BaseURL: srv.URL}).DrawList(context.Background(), 999)
	if !errors.Is(err, ErrNoResult) {
		t.Errorf("err = %v, want ErrNoResult", err)
	}
}

func TestGLONullResponseIsNoResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"statusMessage":"ok","statusCode":200,"status":true,"response":null}`)
	}))
	defer srv.Close()

	_, err := (&GLOClient{BaseURL: srv.URL}).Draw(context.Background(), time.Date(2026, 9, 1, 0, 0, 0, 0, bangkok))
	if !errors.Is(err, ErrNoResult) {
		t.Errorf("err = %v, want ErrNoResult", err)
	}
}

func TestGLOBadEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"statusCode":500,"status":false,"response":null}`)
	}))
	defer srv.Close()

	_, err := (&GLOClient{BaseURL: srv.URL}).Latest(context.Background())
	if !errors.Is(err, ErrGLOResponse) {
		t.Errorf("err = %v, want ErrGLOResponse", err)
	}
}

func TestGLOTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()

	client := &GLOClient{BaseURL: srv.URL, Client: &http.Client{Timeout: 50 * time.Millisecond}}
	if _, err := client.Latest(context.Background()); err == nil {
		t.Error("want timeout error, got nil")
	}
}
