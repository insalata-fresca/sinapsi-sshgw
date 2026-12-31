// Command table checks a rule file or emits a framed table request.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/rulefile"
	"os"
)

func main() {
	check := flag.Bool("check", false, "validate only")
	flag.Parse()
	r, err := rulefile.Read4(flag.Args()...)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// SPEC: wire output means a complete framed table operation.
	if !*check {
		b, _ := c.TableBody4(r.TableID, r.Table)
		if _, err = os.Stdout.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
