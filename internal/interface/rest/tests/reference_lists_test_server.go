package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// referenceListServer stands in for IANA and ICANN: it serves a registrar ID
// registry of as many registrars as the test asks for and a small reserved
// names file, and answers "not modified" to a caller that already holds the
// file, so the refresh endpoints run without the network.
var referenceListServer *httptest.Server

// referenceLists is what the server serves; tests change it to stand for a
// new or a truncated file.
var referenceLists = struct {
	sync.Mutex
	registrars int
	modified   time.Time
}{registrars: 40, modified: time.Date(2026, 12, 18, 14, 30, 0, 0, time.UTC)}

// publishRegistrars makes the server serve n registrars as a file changed
// at modified.
func publishRegistrars(n int, modified time.Time) {
	referenceLists.Lock()
	defer referenceLists.Unlock()
	referenceLists.registrars, referenceLists.modified = n, modified
}

func newReferenceListServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		referenceLists.Lock()
		n, modified := referenceLists.registrars, referenceLists.modified
		referenceLists.Unlock()
		w.Header().Set("Last-Modified", modified.Format(http.TimeFormat))
		if since, err := http.ParseTime(r.Header.Get("If-Modified-Since")); err == nil && !modified.After(since) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		switch r.URL.Path {
		case "/registrar-ids.xml":
			var b strings.Builder
			b.WriteString(`<registry xmlns="http://www.iana.org/assignments" id="registrar-ids"><updated>2026-12-18</updated><registry id="registrar-ids-1">`)
			for i := 0; i < n; i++ {
				fmt.Fprintf(&b, `<record><value>%d</value><name>Listed Registrar %d</name><status>Accredited</status></record>`, 870000+i, i)
			}
			b.WriteString(`<record><value>10000-65535</value><name>Unassigned</name><status>Reserved</status></record></registry></registry>`)
			_, _ = w.Write([]byte(b.String()))
		case "/ReservedNames.xml":
			_, _ = w.Write([]byte(`<registry id="reserved-names"><registry id="igo"><record><label1>fixture-igo</label1><label2>xn--fixture-igo</label2></record></registry></registry>`))
		default:
			http.NotFound(w, r)
		}
	}))
}
