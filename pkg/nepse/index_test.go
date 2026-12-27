package nepse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// indexHistoryJSON is a real /api/nots/index/history/58?size=2 response, trimmed to one row.
const indexHistoryJSON = `{"content":[{"id":70445,"businessDate":"2026-12-23","exchangeIndexId":58,"closingIndex":2573.58,"openIndex":2566.35,"highIndex":2579.54,"lowIndex":2564.76,"fiftyTwoWeekHigh":2960.40,"fiftyTwoWeekLow":2513.42,"turnoverValue":4248900271.4000,"turnoverVolume":11749406,"totalTransaction":41613,"absChange":4.82,"percentageChange":0.18}],"pageable":{"sort":{"sorted":false,"unsorted":true,"empty":true},"offset":0,"pageNumber":0,"pageSize":2,"paged":true,"unpaged":false},"last":false,"totalPages":116,"totalElements":231,"size":2,"number":0,"sort":{"sorted":false,"unsorted":true,"empty":true},"first":true,"numberOfElements":2,"empty":false}`

func TestGetIndexHistory(t *testing.T) {
	c := newTestClient(t, map[string]string{"/api/nots/index/history/58": indexHistoryJSON})

	p, err := c.GetIndexHistory(context.Background(), NepseIndexID, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if p.Number != 0 || p.Size != 2 || p.TotalPages != 116 || p.TotalElements != 231 || p.Last || len(p.Items) != 1 {
		t.Errorf("unexpected page: %+v", p)
	}

	want := IndexDay{
		BusinessDate: "2026-12-23", IndexID: 58, Open: 2566.35, High: 2579.54, Low: 2564.76, Close: 2573.58,
		Change: 4.82, PercentageChange: 0.18, FiftyTwoWeekHigh: 2960.40, FiftyTwoWeekLow: 2513.42,
		TurnoverValue: 4248900271.40, TurnoverVolume: 11749406, TotalTransactions: 41613,
	}
	if *p.Items[0] != want {
		t.Errorf("got %+v, want %+v", *p.Items[0], want)
	}
}

func TestGetIndexHistoryQuery(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/authenticate/prove" {
			_, _ = w.Write([]byte(`{"accessToken":"` + strings.Repeat("abcdefghij", 15) + `","salt2":456}`))
			return
		}
		got = append(got, r.URL.RequestURI())
		_, _ = w.Write([]byte(`{"content":[]}`))
	}))
	defer srv.Close()

	c, err := NewClient(WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{50, 0} {
		if _, err := c.GetIndexHistory(context.Background(), SensitiveIndexID, 3, size); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{"/api/nots/index/history/57?page=3&size=50", "/api/nots/index/history/57?page=3"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %q, want %q", got, want)
	}
}
