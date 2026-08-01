package lotto

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// sanookLabels maps the Thai label text used on the Sanook page to our prize keys.
var sanookLabels = map[string]string{
	"รางวัลที่ 1":   "first",
	"เลขหน้า 3 ตัว": "front3",
	"เลขท้าย 3 ตัว": "back3",
	"เลขท้าย 2 ตัว": "last2",
}

// ParseSanook extracts the newest completed draw from the Sanook lotto page.
//
// The page lists one <article class="lotto-check__article"> per draw, newest
// first. Numbers are anchored to their Thai label (<small
// class="lotto-check__item">) rather than taken positionally, because number
// order does not always match label order across sources. The first article
// that yields a complete, valid result wins — an incomplete article (e.g. a
// pending draw) is skipped.
func ParseSanook(page []byte) (*Result, error) {
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSanookParse, err)
	}
	var articles []*html.Node
	findArticles(doc, &articles)
	if len(articles) == 0 {
		return nil, fmt.Errorf("%w: no lotto-check__article blocks", ErrSanookParse)
	}
	var firstErr error
	for _, article := range articles {
		res, err := parseArticle(article)
		if err == nil {
			return res, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return nil, firstErr
}

func findArticles(n *html.Node, out *[]*html.Node) {
	if n.Type == html.ElementNode && hasClass(n, "lotto-check__article") {
		*out = append(*out, n)
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		findArticles(c, out)
	}
}

func parseArticle(article *html.Node) (*Result, error) {
	var (
		drawDate time.Time
		buckets  = map[string][]string{}
		label    string
	)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch {
			case n.Data == "time":
				if dt := attr(n, "datetime"); dt != "" && drawDate.IsZero() {
					if t, err := time.ParseInLocation("2006-01-02 15:04", dt, bangkok); err == nil {
						drawDate = t
					} else if t, err := time.ParseInLocation("2006-01-02", dt, bangkok); err == nil {
						drawDate = t
					}
				}
			case hasClass(n, "lotto-check__item"):
				text := normalizeSpace(textContent(n))
				if key, ok := sanookLabels[text]; ok {
					label = key
				} else {
					label = ""
				}
			case hasClass(n, "lotto__number"):
				if label != "" {
					if v := normalizeSpace(textContent(n)); v != "" {
						buckets[label] = append(buckets[label], v)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(article)

	if drawDate.IsZero() {
		// Fall back to the Thai date in the article title text.
		t, err := ParseThaiDate(textContent(article))
		if err != nil {
			return nil, fmt.Errorf("%w: no draw date in article", ErrSanookParse)
		}
		drawDate = t
	}

	prizes := make(map[string]Prize, len(buckets))
	for key, numbers := range buckets {
		meta, ok := prizeMeta(key)
		if !ok {
			continue
		}
		if len(numbers) != meta.Count {
			return nil, fmt.Errorf("%w: prize %s has %d numbers, want %d", ErrSanookParse, key, len(numbers), meta.Count)
		}
		for _, v := range numbers {
			if len(v) != meta.Digits || !allDigits(v) {
				return nil, fmt.Errorf("%w: prize %s has invalid number %q", ErrSanookParse, key, v)
			}
		}
		prizes[key] = Prize{Label: meta.Label, Amount: meta.DefaultAmount, Numbers: numbers}
	}
	for _, required := range []string{"first", "front3", "back3", "last2"} {
		if _, ok := prizes[required]; !ok {
			return nil, fmt.Errorf("%w: missing prize %s", ErrSanookParse, required)
		}
	}
	return &Result{
		DrawDate:     drawDate.Format("2006-01-02"),
		DrawDateThai: FormatThaiDate(drawDate),
		Status:       StatusPreliminary,
		Source:       SourceSanook,
		Prizes:       prizes,
	}, nil
}

func hasClass(n *html.Node, class string) bool {
	for _, c := range strings.Fields(attr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func textContent(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}
