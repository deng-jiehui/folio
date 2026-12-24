//go:build lab

package messaging

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"
)

func TestLabOutbox(t *testing.T) {
	if os.Getenv("FOLIO_LAB") != "1" {
		t.Skip("仅限 scripts/lab.sh")
	}
	db := openOutboxTestDB(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	client, err := kgo.NewClient(kgo.SeedBrokers("127.0.0.1:9092"))
	check(err)
	defer client.Close()
	p := NewPublisher(db, client)
	fill := func(n int) {
		_, err := db.ExecContext(ctx, `INSERT INTO outbox(id,aggregate,aggregate_id,type,payload)
			SELECT UNHEX(CONCAT('00000000000070008000',LPAD(HEX(n),12,'0'))),'post',
			UNHEX(CONCAT('00000000000170008000',LPAD(HEX(n),12,'0'))),'post.updated',JSON_OBJECT('author_id',n)
			FROM folio.lab_numbers WHERE n<=?`, n)
		check(err)
	}
	for round := range 4 {
		for j := range 3 {
			workers := 1 << ((round + j) % 3)
			n := 10000
			if round == 0 {
				n = 1000
			}
			_, err := db.ExecContext(ctx, "TRUNCATE TABLE outbox")
			check(err)
			fill(n)
			var g errgroup.Group
			start := time.Now()
			for range workers {
				g.Go(func() error {
					for {
						batch, cancel := context.WithTimeout(ctx, publishTimeout)
						sent, err := p.publishBatch(batch)
						cancel()
						if err != nil || sent == 0 {
							return err
						}
					}
				})
			}
			check(g.Wait())
			duration := time.Since(start)
			var confirmed int
			check(db.GetContext(ctx, &confirmed, "SELECT COUNT(*) FROM outbox WHERE sent_at IS NOT NULL AND claim_token IS NULL"))
			if confirmed != n {
				t.Fatalf("confirmed %d/%d", confirmed, n)
			}
			t.Logf("round=%d workers=%d n=%d elapsed=%s messages/s=%.0f", round, workers, n, duration, float64(n)/duration.Seconds())
		}
	}
	_, err = db.ExecContext(ctx, "TRUNCATE TABLE outbox")
	check(err)
	fill(100)
	start := time.Now()
	batch, err := p.claim(ctx)
	check(err)
	check(p.send(ctx, batch.messages))
	// 故意不确认，按正常的空轮询间隔等租约真实到期。
	for {
		n, err := p.publishBatch(ctx)
		check(err)
		if n == 100 {
			break
		}
		if time.Since(start) > 25*time.Second {
			t.Fatal("reclaim timeout")
		}
		time.Sleep(publishInterval)
	}
	n, err := p.confirm(ctx, batch)
	check(err)
	if n != 0 {
		t.Fatal("stale confirmation updated rows")
	}
	t.Logf("reclaimed=100 elapsed=%s stale_confirmed=%d", time.Since(start), n)
}
