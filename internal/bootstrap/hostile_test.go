package bootstrap

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"testing"
	"time"

	"qti3-validator/internal/app"
	"qti3-validator/internal/domain/qti"
	"qti3-validator/internal/testutil"
)

// containerMemory is an app.Memory with the numbers of the service in a
// container of 256 MiB, where one document may take 161 MiB and one package
// may keep 7.5 MiB.
type containerMemory struct{ most, kept int64 }

func (*containerMemory) Limit() int64     { return 161 << 20 }
func (*containerMemory) KeepLimit() int64 { return 15 << 19 }

func (m *containerMemory) TryReserve(n int64) bool {
	if n > m.Limit() {
		return false
	}
	m.most = max(m.most, n)
	return true
}

func (m *containerMemory) Reserve(_ context.Context, n int64) error {
	if !m.TryReserve(n) {
		return app.ErrMemoryExceeded
	}
	return nil
}

func (m *containerMemory) Keep(n int64) bool {
	m.kept = max(m.kept, n)
	return n <= m.KeepLimit()
}

// peakDuring returns the most the heap held above what it held before, while
// f ran, with a collector that runs often.
func peakDuring(f func()) int64 {
	defer debug.SetGCPercent(debug.SetGCPercent(10))
	runtime.GC()
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	read := func() int64 { metrics.Read(sample); return int64(sample[0].Value.Uint64()) }
	base, peak := read(), int64(0)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(200 * time.Microsecond):
				peak = max(peak, read()-base)
			}
		}
	}()
	f()
	close(stop)
	<-done
	return peak
}

const hostileManifest = `<manifest xmlns="` + qti.NamespaceManifest + `" identifier="m">`

// hostilePackage is a package of n files with the same document.
func hostilePackage(n int, doc string) []zipEntry {
	entries := make([]zipEntry, 0, n+1)
	entries = append(entries, zipEntry{"imsmanifest.xml", manifestOf(rep(n, each(`<resource identifier="r%d" type="imsqti_item_xmlv3p0" href="i%d.xml"/>`)), "")})
	for i := range n {
		entries = append(entries, zipEntry{fmt.Sprintf("i%d.xml", i), doc})
	}
	return entries
}

// Documents and packages made to take far more memory than their size, by
// other means than the nodes of their documents: each of them ended the
// service in a container of 256 MiB (OOMKilled) before what they take was
// bound or reserved. What a validation holds stays within what it reserved
// and what it may keep, and the outcome says what is wrong.
func TestHostileInputStaysWithinItsMemory(t *testing.T) {
	if raceEnabled || testing.Short() {
		t.Skip("measures the heap: not with the race detector, which changes it, nor in short mode")
	}
	v, err := NewValidator(Options{})
	if err != nil {
		t.Fatal(err)
	}
	attributes := `<x xmlns="urn:x"><y` + rep(700_000, func(i int) string { return fmt.Sprintf(` a%x=""`, i) }) + `/></x>`
	long := strings.Repeat("n", 12_000)
	longPath := itemOpen + `<qti-item-body>` + strings.Repeat("<"+long+">", 200) + strings.Repeat(`<p foo="1"/>`, 150) + strings.Repeat("</"+long+">", 200) + `</qti-item-body></qti-assessment-item>`
	section := `<qti-assessment-section xmlns="` + qti.NamespaceASI + `" identifier="S" title="s" visible="true">` +
		rep(100, each(`<qti-assessment-item-ref identifier="I%d" href="`+strings.Repeat("d", 1800)+`"/>`)) + `</qti-assessment-section>`
	sharedSections := hostilePackage(900, testHead+partHead+`<qti-assessment-section-ref identifier="a" href="i0.xml"/><qti-assessment-section-ref identifier="b" href="i1.xml"/></qti-test-part></qti-assessment-test>`)
	sharedSections[1].data, sharedSections[2].data = section, section
	for _, tc := range []struct {
		name string
		doc  string
		pkg  []zipEntry
		want qti.Code // among the findings
	}{
		{name: "manifest nested without end", doc: hostileManifest + strings.Repeat(`<a>`, 2_500_000), want: qti.CodeTooLarge},
		{name: "manifest nested without end in a package", pkg: []zipEntry{{"imsmanifest.xml", hostileManifest + strings.Repeat(`<a>`, 2_500_000)}}, want: qti.CodeTooLarge},
		{name: "manifest of many files", pkg: []zipEntry{{"imsmanifest.xml", hostileManifest + `<resources><resource type="imsqti_item_xmlv3p0">` +
			rep(400_000, func(i int) string { return fmt.Sprintf(`<file href="%x"/>`, i) })}}, want: qti.CodeTooLarge},
		{name: "item nested without end in a package", pkg: hostilePackage(1, itemOpen+strings.Repeat(`<a>`, 700_000)), want: qti.CodeTooLarge},
		{name: "many attributes, not QTI", doc: attributes, want: qti.CodeLimitExceeded},
		{name: "many attributes, not QTI, in a package", pkg: hostilePackage(1, attributes), want: qti.CodeLimitExceeded},
		{name: "references to missing files", pkg: hostilePackage(3, itemOpen+`<qti-item-body><p>`+strings.Repeat(`<img src="x" alt=""/>`, 150_000)+`</p></qti-item-body></qti-assessment-item>`), want: qti.CodeFindingsOmitted},
		{name: "many files with many errors", pkg: hostilePackage(900, itemOpen+`<qti-item-body>`+strings.Repeat(`<div foo="1"/>`, 120)+`</qti-item-body></qti-assessment-item>`), want: qti.CodeFindingsOmitted},
		{name: "errors with a long path", doc: longPath, want: qti.CodeTooLarge},
		{name: "errors with a long path in a package", pkg: hostilePackage(1, longPath), want: qti.CodeTooLarge},
		{name: "XIncludes with a long path", pkg: hostilePackage(1, strings.ReplaceAll(longPath, `<p foo="1"/>`, `<xi:include xmlns:xi="http://www.w3.org/2001/XInclude" href="i0.xml"/>`)), want: qti.CodeTooLarge},
		{name: "manifest nested after a markup declaration", doc: hostileManifest + `<!X ">" "<!--">` + strings.Repeat(`<a>`, 2_500_000), want: qti.CodeInvalidXML},
		{name: "manifest of nested xml:base", pkg: []zipEntry{{"imsmanifest.xml", hostileManifest + strings.Repeat(`<a xml:base="`+strings.Repeat("b", 20_000)+`">`, 250) + strings.Repeat(`</a>`, 250) + `</manifest>`}}, want: qti.CodeValidation},
		{name: "tests that share sections with long names", pkg: sharedSections, want: qti.CodeFindingsOmitted},
		{name: "XIncludes in a long namespace", pkg: hostilePackage(1, itemOpen+`<qti-item-body><x xmlns="`+strings.Repeat("n", 2_000_000)+`">`+strings.Repeat(`<y>`, 200)+strings.Repeat(`<xi:include xmlns:xi="http://www.w3.org/2001/XInclude" href="i0.xml"/>`, 200)+strings.Repeat(`</y>`, 200)+`</x></qti-item-body></qti-assessment-item>`), want: qti.CodeValidation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data []byte
			if tc.pkg != nil {
				data = zipOf(t, tc.pkg)
			} else {
				data = []byte(tc.doc)
			}
			m := &containerMemory{}
			ctx := app.WithMemory(t.Context(), m)
			codes := map[qti.Code]int{}
			count := func(lists ...[]qti.Finding) {
				for _, l := range lists {
					for _, f := range l {
						codes[f.Code]++
					}
				}
			}
			peak := peakDuring(func() {
				if tc.pkg == nil {
					res := v.ValidateDocument(ctx, app.ValidateDocument{Document: bytes.NewReader(data), Size: int64(len(data))})
					count(res.Errors, res.Warnings)
					return
				}
				res := v.ValidatePackage(ctx, app.ValidatePackage{Package: bytes.NewReader(data), Size: int64(len(data))})
				count(res.Errors, res.Warnings)
				for _, f := range res.Files {
					count(f.Errors, f.Warnings)
				}
			})
			const mib = 1 << 20
			t.Logf("%.2f MiB of input: at most %d MiB held, %d MiB reserved and %.1f MiB kept; %v", float64(len(data))/mib, peak/mib, m.most/mib, float64(m.kept)/mib, codes)
			// A tenth, and some MiB, for garbage that is not collected yet:
			// what each of these took before was hundreds.
			if most := (m.most + m.kept) * 11 / 10; peak > most+24*mib {
				t.Errorf("held %d MiB, more than the %d MiB reserved and kept", peak/mib, (m.most+m.kept)/mib)
			}
			if codes[tc.want] == 0 {
				t.Errorf("got %v, want a finding with code %s", codes, tc.want)
			}
		})
	}
}

// The checks of the references between files stop when time runs out, and
// take no more than in proportion to the references, however the tests and
// sections of a package include each other.
func TestReferenceChecksStop(t *testing.T) {
	const n = 300
	section := `<qti-assessment-section xmlns="` + qti.NamespaceASI + `" identifier="S" title="s" visible="true">` +
		rep(20, each(`<qti-assessment-item-ref identifier="I%d" href="i"/>`)) + `</qti-assessment-section>`
	refs := rep(n, each(`<qti-assessment-section-ref identifier="s%d" href="i%d.xml"/>`))
	test := testHead + partHead + refs + refs + `</qti-test-part></qti-assessment-test>`
	entries := hostilePackage(2*n, "")
	for i := range entries[1:] {
		if entries[i+1].data = section; i >= n {
			entries[i+1].data = test
		}
	}
	data := zipOf(t, entries)
	v, err := NewValidator(Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	start := time.Now()
	res := v.ValidatePackage(ctx, app.ValidatePackage{Package: bytes.NewReader(data), Size: int64(len(data))})
	t.Logf("%v, %d errors of the package", time.Since(start), len(res.Errors))
	if res.Outcome == qti.OutcomeTooComplex {
		t.Errorf("got %v %+v", res.Outcome, res.Errors)
	}
}

// The references of a fragment, which is read twice, count once: here they
// take more than half of what a package may keep.
func TestFragmentReferencesCountOnce(t *testing.T) {
	fragment := `<qti-test-part xmlns="` + qti.NamespaceASI + `" identifier="P" navigation-mode="linear" submission-mode="individual"><qti-assessment-section identifier="S" title="s" visible="true">` +
		rep(5000, each(`<qti-assessment-item-ref identifier="I%d" href="i.xml"/>`)) + `</qti-assessment-section></qti-test-part>`
	item := itemOpen + `<qti-item-body><p>x</p></qti-item-body></qti-assessment-item>`
	resources := `<resource identifier="f" type="` + qti.ResourceTypeFragment + `" href="f.xml"><file href="f.xml"/></resource>` +
		`<resource identifier="i" type="imsqti_item_xmlv3p0" href="i.xml"><file href="i.xml"/></resource>`
	v, err := NewValidator(Options{})
	if err != nil {
		t.Fatal(err)
	}
	validate := func(manifest string) qti.PackageResult {
		data := zipOf(t, []zipEntry{{"imsmanifest.xml", manifest}, {"f.xml", fragment}, {"i.xml", item}})
		return v.ValidatePackage(app.WithMemory(t.Context(), &containerMemory{}), app.ValidatePackage{Package: bytes.NewReader(data), Size: int64(len(data))})
	}
	manifest := manifestOf(resources, "")
	if res := validate(manifest); len(res.Errors) > 0 {
		t.Errorf("got %+v", res.Errors)
	}
	// A manifest with a DOCTYPE is refused, and still says what its files are.
	at := strings.Index(manifest, "<manifest")
	res := validate(manifest[:at] + "<!DOCTYPE manifest>" + manifest[at:])
	for _, f := range res.Files {
		if f.File == "f.xml" && f.Skipped {
			t.Errorf("the fragment is skipped: %+v", f)
		}
	}
}

// FuzzValidate looks for input that makes the validator panic, fail inside
// or give more findings than its limits: any document, on its own and in a
// package, and any bytes as a package.
//
//	go test -run '^$' -fuzz FuzzValidate -fuzztime 1m ./internal/bootstrap
func FuzzValidate(f *testing.F) {
	v, err := NewValidator(Options{Limits: qti.Limits{MaxErrors: 5}})
	if err != nil {
		f.Fatal(err)
	}
	for _, doc := range fuzzSeeds(f) {
		f.Add(doc)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		check := func(what string, outcome qti.Outcome, errs []qti.Finding) {
			// Five, and one that says why the validation stopped.
			if outcome == qti.OutcomeInternal || len(errs) > 6 {
				t.Errorf("%s: %v, %d errors: %+v", what, outcome, len(errs), errs)
			}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		res := v.ValidateDocument(ctx, app.ValidateDocument{Document: bytes.NewReader(data)})
		check("document", res.Outcome, res.Errors)
		packages := [][]byte{data}
		for _, kind := range []string{"imsqti_item_xmlv3p0", qti.ResourceTypeFragment} {
			manifest := manifestOf(`<resource identifier="r" type="`+kind+`" href="a.xml"><file href="a.xml"/></resource>`, "")
			packages = append(packages, zipOf(t, []zipEntry{{"imsmanifest.xml", manifest}, {"a.xml", string(data)}}))
		}
		packages = append(packages, zipOf(t, []zipEntry{{"imsmanifest.xml", string(data)}, {"a.xml", string(data)}}))
		for i, p := range packages {
			res := v.ValidatePackage(ctx, app.ValidatePackage{Package: bytes.NewReader(p), Size: int64(len(p))})
			what := fmt.Sprintf("package %d", i)
			check(what, res.Outcome, nil)
			for _, file := range res.Files {
				if len(file.Errors) > 11 { // those of the document, and as many of its references
					t.Errorf("%s: %d errors: %+v", what, len(file.Errors), file.Errors)
				}
			}
		}
		if ctx.Err() != nil {
			t.Errorf("%d bytes took over 20 s", len(data))
		}
	})
}

// fuzzSeeds are the documents and packages of testdata.
func fuzzSeeds(f *testing.F) [][]byte {
	f.Helper()
	var seeds [][]byte
	for _, pattern := range []string{"valid/*.xml", "invalid/*.xml", "package/*", "additional-checks/docs/*.xml", "schematron/docs/*0.xml", "features/php-qti3/*.zip"} {
		files, err := filepath.Glob(testutil.Testdata(pattern))
		if err != nil {
			f.Fatal(err)
		}
		for _, name := range files {
			if info, err := os.Stat(name); err != nil || info.IsDir() || info.Size() > 64<<10 {
				continue
			}
			data, err := os.ReadFile(name)
			if err != nil {
				f.Fatal(err)
			}
			seeds = append(seeds, data)
		}
	}
	if len(seeds) < 20 {
		f.Fatalf("only %d seeds", len(seeds))
	}
	return seeds
}
