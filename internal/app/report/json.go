package report

import (
	"bufio"
	"encoding/json"
	"io"
)

// WriteJSON writes the report as JSON and a line break, byte for byte what
// json.Encoder writes. The encoder makes the whole text in memory before it
// writes any of it; this holds one item at a time.
func (r *Report) WriteJSON(w io.Writer) error {
	out := bufio.NewWriterSize(w, 16<<10)
	enc := &reportEncoder{out: out}
	enc.field(`{"id":`, r.ID)
	enc.field(`,"generated":`, r.Generated)
	enc.field(`,"generator":`, r.Generator)
	enc.field(`,"input":`, r.Input)
	enc.field(`,"specification":`, r.Specification)
	enc.field(`,"summary":`, r.Summary)
	enc.items(`,"fatals":`, r.Fatals)
	enc.items(`,"errors":`, r.Errors)
	enc.items(`,"warnings":`, r.Warnings)
	enc.items(`,"exceptions":`, r.Exceptions)
	enc.items(`,"notRun":`, r.NotRun)
	enc.items(`,"valids":`, r.Valids)
	enc.text("}\n")
	if enc.err != nil {
		return enc.err
	}
	return out.Flush()
}

// reportEncoder writes the parts of a report until the first error.
type reportEncoder struct {
	out *bufio.Writer
	err error
}

func (e *reportEncoder) text(s string) {
	if e.err == nil {
		_, e.err = e.out.WriteString(s)
	}
}

func (e *reportEncoder) value(v any) {
	if e.err != nil {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		e.err = err
		return
	}
	_, e.err = e.out.Write(data)
}

func (e *reportEncoder) field(name string, v any) {
	e.text(name)
	e.value(v)
}

func (e *reportEncoder) items(name string, items []Item) {
	e.text(name)
	if items == nil {
		e.text("null")
		return
	}
	e.text("[")
	for i := range items {
		if e.err != nil {
			return
		}
		if i > 0 {
			e.text(",")
		}
		e.value(&items[i])
	}
	e.text("]")
}
