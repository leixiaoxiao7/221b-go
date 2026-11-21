package casefeed

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// ComputeHash implements the frozen hash formula from §5.2:
// hash = sha256(prevHash || seq(8字节大端) || type || caseID || actorSub || actorAct ||
//               at.UTC().Format(time.RFC3339Nano) || json.Marshal(payload))
func ComputeHash(ev *model.Event) ([]byte, error) {
	h := sha256.New()

	// prevHash (empty for first event)
	h.Write(ev.PrevHash)

	// seq as 8-byte big-endian
	var seqBuf [8]byte
	binary.BigEndian.PutUint64(seqBuf[:], uint64(ev.Seq))
	h.Write(seqBuf[:])

	// type, caseID, actorSub, actorAct
	h.Write([]byte(ev.Type))
	h.Write([]byte(ev.CaseID))
	h.Write([]byte(ev.ActorSub))
	h.Write([]byte(ev.ActorAct))

	// at in UTC with RFC3339Nano
	h.Write([]byte(ev.At.UTC().Format(time.RFC3339Nano)))

	// payload as JSON (encoding/json sorts map keys automatically)
	if ev.Payload != nil {
		payloadJSON, err := json.Marshal(ev.Payload)
		if err != nil {
			return nil, err
		}
		h.Write(payloadJSON)
	}

	return h.Sum(nil), nil
}
