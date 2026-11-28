// Command readall reads every transcript it is given a folder of with the
// reader of this tree, from nothing, and prints one line of counts for
// each: for a comparison of two versions of the reader. It prints a hash
// of the path, never the path or any text of a transcript.
package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/appshapes/tally/internal/reader"
)

func main() {
	files, _ := filepath.Glob(filepath.Join(os.Args[1], "*", "*.jsonl"))
	sort.Strings(files)
	for _, f := range files {
		res, err := reader.Read(f, nil, time.Time{})
		sum := sha256.Sum256([]byte(f))
		if err != nil {
			fmt.Printf("%x error\n", sum[:6])
			continue
		}
		models := make([]string, 0, len(res.Models))
		for m := range res.Models {
			models = append(models, m)
		}
		sort.Strings(models)
		line := fmt.Sprintf("%x files %d left %d waited %d last %d", sum[:6], len(res.Files), len(res.LeftOut), res.Waited.Milliseconds(), res.LastRecord.Unix())
		for _, m := range models {
			c := res.Models[m]
			line += fmt.Sprintf(" | %s %d %d %d %d %d %d %d %d", m, c.Calls, c.Input, c.Output, c.CacheRead, c.CacheWrite5m, c.CacheWrite1h, c.CacheWriteUnsplit, c.FastCalls)
		}
		fmt.Println(line)
	}
}
