package render

import (
	"bytes"
	"fmt"
	"io"
	"strconv"

	"github.com/diegopacheco/golang-playground/pocs/sync-pool-fun/internal/record"
)

type bufferPool interface {
	Get() *bytes.Buffer
	Put(b *bytes.Buffer) bool
}

func Write(buf *bytes.Buffer, r record.Record) {
	buf.WriteString(`{"id":`)
	buf.Write(strconv.AppendInt(buf.AvailableBuffer(), int64(r.ID), 10))
	buf.WriteString(`,"name":`)
	buf.Write(strconv.AppendQuote(buf.AvailableBuffer(), r.Name))
	buf.WriteString(`,"email":`)
	buf.Write(strconv.AppendQuote(buf.AvailableBuffer(), r.Email))
	buf.WriteString(`,"tags":[`)
	for i, tag := range r.Tags {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.Write(strconv.AppendQuote(buf.AvailableBuffer(), tag))
	}
	buf.WriteString(`],"score":`)
	buf.Write(strconv.AppendFloat(buf.AvailableBuffer(), r.Score, 'f', 1, 64))
	buf.WriteString(`,"active":`)
	buf.Write(strconv.AppendBool(buf.AvailableBuffer(), r.Active))
	buf.WriteString(`,"note":`)
	buf.Write(strconv.AppendQuote(buf.AvailableBuffer(), r.Note))
	buf.WriteString("}\n")
}

func Plain(w io.Writer, recs []record.Record) error {
	for _, r := range recs {
		buf := new(bytes.Buffer)
		Write(buf, r)
		if _, err := buf.WriteTo(w); err != nil {
			return fmt.Errorf("write record %d: %w", r.ID, err)
		}
	}
	return nil
}

func Pooled(w io.Writer, recs []record.Record, pool bufferPool) error {
	for _, r := range recs {
		buf := pool.Get()
		Write(buf, r)
		_, err := buf.WriteTo(w)
		pool.Put(buf)
		if err != nil {
			return fmt.Errorf("write record %d: %w", r.ID, err)
		}
	}
	return nil
}
