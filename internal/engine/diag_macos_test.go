package engine

// Throwaway diagnosis for TestRetryOfAnArticleBrokenOffGoesToTheBackupFirst on macOS.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/NuvioMedia/nuvio-usenet-engine/internal/testsupport/nntpserver"
	"github.com/javi11/nntppool/v4"
)

var diagDigits = regexp.MustCompile(`[0-9]+`)

func diagKind(err error) string {
	if err == nil {
		return "ok"
	}
	var kinds []string
	for name, target := range map[string]error{
		"EOF": io.EOF, "UnexpectedEOF": io.ErrUnexpectedEOF, "ErrClosed": net.ErrClosed,
		"ECONNRESET": syscall.ECONNRESET, "EPIPE": syscall.EPIPE, "ECONNABORTED": syscall.ECONNABORTED,
		"NotFound": nntppool.ErrArticleNotFound,
	} {
		if errors.Is(err, target) {
			kinds = append(kinds, name)
		}
	}
	sort.Strings(kinds)
	return "[" + strings.Join(kinds, ",") + "] " + diagDigits.ReplaceAllString(err.Error(), "N")
}

func diagTally(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "\n      %3d × %s", m[k], k)
	}
	return b.String()
}

func TestDiagBrokenOffThenPriority(t *testing.T) {
	for _, wait := range []time.Duration{0, time.Millisecond, 10 * time.Millisecond, 100 * time.Millisecond, 1500 * time.Millisecond} {
		runs := 40
		if wait >= time.Second {
			runs = 6
		}
		cutErrs, thirdErrs, conns := map[string]int{}, map[string]int{}, map[string]int{}
		wrong := 0
		for i := 0; i < runs; i++ {
			primary, err := nntpserver.New(nntpserver.Config{ArticleSize: 4096, CutAfter: map[string]int{"cut@test": 512}})
			if err != nil {
				t.Fatal(err)
			}
			backup, err := nntpserver.New(nntpserver.Config{ArticleSize: 4096})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			var pools providerPools
			lease, err := pools.acquireForRequest(ctx, ctx, []nntppool.Provider{
				{Host: primary.Addr(), Connections: 2, SkipPing: true},
				{Host: backup.Addr(), Connections: 2, SkipPing: true},
			}, []int{0, 1}, false)
			if err != nil {
				t.Fatal(err)
			}
			_, err = lease.BodyStream(ctx, "cut@test", io.Discard)
			cutErrs[diagKind(err)]++
			_, _ = lease.BodyStream(ctx, "cut@test", io.Discard)
			time.Sleep(wait)
			before := primary.Counters()
			// The primary alone, so its own error is visible.
			_, err = lease.clients[0].BodyStream(ctx, "present@test", io.Discard)
			after := primary.Counters()
			thirdErrs[diagKind(err)]++
			conns[fmt.Sprintf("conns %d→%d, bodies +%d", before.Conns, after.Conns, after.Bodies-before.Bodies)]++
			if err != nil {
				wrong++
			}
			lease.Close()
			cancel()
			primary.Close()
			backup.Close()
		}
		t.Logf("wait %v: primary failed the next article %d/%d\n    cut read:%s\n    next article on primary:%s\n    primary server:%s",
			wait, wrong, runs, diagTally(cutErrs), diagTally(thirdErrs), diagTally(conns))
	}
}
