package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// The headers of a part of a multipart body are kept in memory before the
// request has a slot: more than maxPartHeader of them is refused. The content
// of the parts before the file is not, however long it is.
func TestMultipartPartHeaders(t *testing.T) {
	srv := newTestServer(t, testOptions{})
	file := "--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"i.xml\"\r\n\r\n" + string(testdata(t, "valid/assessment-item.xml")) + "\r\n--b--\r\n"
	field := func(header, content int) string {
		return "--b\r\nContent-Disposition: form-data; name=\"x\"\r\nX-Long: " + strings.Repeat("v", header) + "\r\n\r\n" + strings.Repeat("c", content) + "\r\n"
	}
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"the file alone", file, http.StatusOK},
		{"a long field before it", field(10, 4*maxPartHeader) + file, http.StatusOK},
		{"many fields before it", strings.Repeat(field(1000, 1000), 200) + file, http.StatusOK},
		{"a long header", field(2*maxPartHeader, 10) + file, http.StatusBadRequest},
	} {
		if status, body := post(t, srv.URL+"/api/validate", "multipart/form-data; boundary=b", []byte(tc.body)); status != tc.want {
			t.Errorf("%s: got %d %v, want %d", tc.name, status, body, tc.want)
		}
	}
}

// What packages keep comes from a part of the budget of its own: it leaves
// the other parts as they are, stays while the package waits, and goes back
// when its request ends.
func TestPackagesKeepFromTheirOwnShare(t *testing.T) {
	s := memServer(117*mib, 2, 8) // 9 MiB for what packages keep
	first, second := s.newMemoryHold(noSlot, true), s.newMemoryHold(noSlot, true)
	if got := first.KeepLimit(); got != 9*mib/2 {
		t.Fatalf("limit of one package: %d", got)
	}
	if !first.TryReserve(100*mib) || !first.Keep(first.KeepLimit()) || !second.Keep(second.KeepLimit()) {
		t.Fatalf("no room: %+v", s.mem)
	}
	third := s.newMemoryHold(noSlot, true)
	if third.Keep(mib) || third.busy == "" {
		t.Fatalf("a third package found room: %+v", s.mem)
	}
	first.TryReserve(0)
	if s.mem.usedKept != 9*mib || usedOf(s.mem) != 0 {
		t.Fatalf("after giving back the memory of a document: %+v", s.mem)
	}
	if !first.Keep(mib) || !third.Keep(3*mib) {
		t.Fatalf("no room after another kept less: %+v", s.mem)
	}
	for _, h := range []*memoryHold{first, second, third} {
		h.release()
	}
	if s.mem.usedKept != 0 {
		t.Fatalf("%d bytes still kept", s.mem.usedKept)
	}
}
