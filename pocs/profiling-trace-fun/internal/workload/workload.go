package workload

import (
	"hash/crc32"
	"strconv"
)

const rounds = 8

var Categories = [...]string{"books", "games", "food", "tools", "music"}

type Result struct {
	Lines    int
	Bytes    int
	Checksum uint32
	Totals   [len(Categories)]int
}

type item struct {
	ID       int
	Category int
	Amount   int
}

func itemAt(i int) item {
	return item{ID: i, Category: i % len(Categories), Amount: (i * 7919) % 1000}
}

func summarize(items int, report string, totals [len(Categories)]int) Result {
	return Result{Lines: items, Bytes: len(report), Checksum: crc32.ChecksumIEEE([]byte(report)), Totals: totals}
}

func appendKey(buf []byte, it item, round int) []byte {
	buf = append(buf, Categories[it.Category]...)
	buf = append(buf, ':')
	buf = strconv.AppendInt(buf, int64(it.Amount), 10)
	buf = append(buf, ':')
	return strconv.AppendInt(buf, int64(round), 10)
}
