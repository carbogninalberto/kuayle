package worker

import (
	"bytes"
	"errors"
	"sync"
	"time"
)

// Only whole records can be positively acknowledged after central redaction.
// Keep partial records at the daemon, where the original logs remain replayable.
type outputFrames struct {
	mu        sync.Mutex
	tail      map[string][]byte
	oversized map[string]bool
	send      func(string, []byte) error
}

const recordLimit = maxFrame / 4

func (o *outputFrames) write(stream string, p []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if stream != "stdout" && stream != "stderr" {
		return errors.New("invalid runtime stream")
	}
	var batch []byte
	for len(p) > 0 {
		line, rest, complete := bytes.Cut(p, []byte{'\n'})
		p = rest
		tail := o.tail[stream]
		if !o.oversized[stream] {
			if len(tail)+len(line) > recordLimit {
				if o.oversized == nil {
					o.oversized = map[string]bool{}
				}
				o.oversized[stream] = true
				tail = omittedRecord(tail, line)
			} else {
				tail = append(tail, line...)
			}
		}
		if !complete {
			o.tail[stream] = tail
			break
		}
		if len(batch) > 0 && len(batch)+len(tail)+1 > recordLimit {
			if err := o.send(stream, batch); err != nil {
				return err
			}
			batch = nil
		}
		batch = append(batch, tail...)
		batch = append(batch, '\n')
		delete(o.tail, stream)
		delete(o.oversized, stream)
	}
	if len(batch) > 0 {
		return o.send(stream, batch)
	}
	return nil
}

// A textual prefix could contain half a credential. Preserve only a validated
// Docker timestamp so replay keeps the source of the record.
func omittedRecord(tail, line []byte) []byte {
	const marker = "[worker omitted an oversized output record]"
	var prefix [49]byte
	n := copy(prefix[:], tail)
	n += copy(prefix[n:], line)
	stamp, _, ok := bytes.Cut(prefix[:n], []byte{' '})
	if ok {
		if _, err := time.Parse(time.RFC3339Nano, string(stamp)); err == nil {
			return []byte(string(stamp) + " " + marker)
		}
	}
	return []byte(marker)
}
