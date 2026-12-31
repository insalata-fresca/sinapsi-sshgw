package sshgw

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
)

const (
	testDisk        = "/dev/disk/by-id/example-disk-a"
	addPartition    = "sgdisk --new=1:2048:4095 --typecode=1:EF00 " + testDisk
	deletePartition = "sgdisk --delete=1 " + testDisk
	diskRules       = `policy protected /dev/**
tool sgdisk
source manual
trial none: synthetic loopback
row sgdisk : leaf 1-1 needs-selector disk-check
  slot disk
  opt --print none selector excludes(--delete)
  opt --delete attached pattern(once(chars(123456789)) maybe(0-9) maybe(0-9)) selector effect=2 excludes(--new)
  opt --new attached range(":" 2048) key(":" 999) selector effect=2 needs(--typecode) excludes(--print)
  opt --typecode attached word(BF01 EF00 EF02) key(":" 999) needs(--new)
pass sgdisk --print /dev/disk/by-id/example-disk-a
refuse sgdisk --print /dev/disk/by-id/example-disk-b
`
)

func useDiskRules(t *testing.T) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "rules.txt")
	if err := os.WriteFile(file, []byte(diskRules), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSHGW_RULES", file)
}

func TestDiskSettings(t *testing.T) {
	useDiskRules(t)
	var base string
	for _, field := range []string{"", `,"disks":[]`, `,"disks":["` + testDisk + `"]`} {
		reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"` + field + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		f := &fakeTransport{}
		tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
		if err != nil {
			t.Fatal(err)
		}
		s := tools.targets["default"]
		if field == "" {
			base = s.revision
		}
		listed := strings.Contains(field, testDisk)
		if (s.revision != base) != listed {
			t.Fatal("disk list not bound to revision", field)
		}
		out, _ := callTool(t, tools, "execute-command", `{"cmd":"sgdisk --print `+testDisk+`"}`)
		if out["ok"] != listed || listed && len(f.calls) != 1 {
			t.Fatal(field, out, f.calls)
		}
	}
	for _, value := range []string{`null`, `"x"`, `["/dev/sda"]`, `["` + testDisk + `-part1"]`, `["` + testDisk + `*"]`, `["` + testDisk + `",""]`} {
		reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default","disks":` + value + `}]`))
		if err == nil {
			_, err = testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, nil)
		}
		if err == nil || !strings.Contains(err.Error(), "disks") {
			t.Errorf("invalid disks %s: %v", value, err)
		}
	}
}

func diskOutput(populated bool) (string, string) {
	total, segments, largest, rows := 8125, 1, 8125, ""
	if populated {
		total, segments, largest, rows = 6077, 2, 4063, "  1  2048  4095  1.0 MiB  EF00  \n"
	}
	return fmt.Sprintf(`Disk %s: 8192 sectors, 4.0 MiB
Sector size (logical): 512 bytes
Disk identifier (GUID): 01234567-89AB-CDEF-8123-456789ABCDEF
Partition table holds up to 128 entries
Main partition table begins at sector 2 and ends at sector 33
First usable sector is 34, last usable sector is 8158
Partitions will be aligned on 2048-sector boundaries
Total free space is %d sectors (3.0 MiB)

Number  Start (sector)    End (sector)  Size       Code  Name
%s`, testDisk, total, rows), fmt.Sprintf("\nNo problems found. %d free sectors (3.0 MiB) available in %d\nsegments, the largest of which is %d (2.0 MiB) in size.\n", total, segments, largest)
}

// Only the synthetic SSH peer sees these commands. It accepts one connection.
// Holding the write channel open while opening the read channels is essential.
func TestDiskDispatch(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		standing, delete, stopped, failed bool
	}{
		{name: "create"}, {name: "delete", delete: true}, {name: "standing", standing: true},
		{name: "print warning", stopped: true}, {name: "verify warning", stopped: true},
		{name: "standing warning", standing: true, stopped: true}, {name: "stderr", stopped: true},
		{name: "wrong device", stopped: true}, {name: "partition", stopped: true}, {name: "4096", stopped: true},
		{name: "read exit", stopped: true}, {name: "no status", stopped: true}, {name: "used", stopped: true}, {name: "absent", delete: true, stopped: true},
		{name: "output limit", stopped: true}, {name: "post warning", failed: true},
		{name: "post mismatch", failed: true}, {name: "post device", failed: true}, {name: "write exit", failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useDiskRules(t)
			command := addPartition
			if tc.delete {
				command = deletePartition
			}
			a := newContractApprover()
			var intent atomic.Bool
			var writes, prints, verifies, identities atomic.Int32
			entry := sshtest.Loopback(t, registry.ServerEntry{}, 1, nil, func(_ *ssh.ServerConn, ch ssh.Channel, requests <-chan *ssh.Request) {
				req := <-requests
				if req == nil {
					return // unused mutation channel
				}
				var msg struct{ Command string }
				if req.Type != "exec" || ssh.Unmarshal(req.Payload, &msg) != nil || !intent.Load() {
					t.Error("unexpected request before intent or invalid exec")
					return
				}
				_ = req.Reply(true, nil)
				post := writes.Load() != 0
				if !post && msg.Command != command && a.asked.Load() != 0 {
					t.Error("Use before reads finished")
				}
				populated := post != tc.delete
				if tc.name == "used" || tc.name == "absent" || tc.name == "post mismatch" && post {
					populated = !populated
				}
				printed, verified := diskOutput(populated)
				const suffix = " '" + testDisk + "'"
				var stdout, stderr string
				var status uint32
				switch msg.Command {
				case "LC_ALL=C /usr/bin/lsblk --nodeps --noheadings --raw --output TYPE,MAJ:MIN,LOG-SEC,PHY-SEC --" + suffix:
					i := identities.Add(1)
					stdout = "disk 8:0 512 512\n"
					switch {
					case tc.name == "wrong device" && i == 2 || tc.name == "post device" && post:
						stdout = "disk 8:1 512 512\n"
					case tc.name == "partition":
						stdout = "part 8:1 512 512\n"
					case tc.name == "4096":
						stdout = "disk 8:0 512 4096\n"
					}
				case "LC_ALL=C /usr/sbin/sgdisk --print" + suffix:
					prints.Add(1)
					stdout = printed
					switch tc.name {
					case "print warning", "standing warning":
						stdout = "Recovery\n" + stdout
					case "output limit":
						stdout += strings.Repeat("a", 8192)
					case "stderr":
						stderr = " "
					case "read exit":
						status = 1
					}
				case "LC_ALL=C /usr/sbin/sgdisk --verify" + suffix:
					verifies.Add(1)
					stdout = verified
					if tc.name == "verify warning" || tc.name == "post warning" && post {
						stdout += "Unexpected\n"
					}
				case command:
					writes.Add(1)
					if prints.Load() != 1 || verifies.Load() != 1 || identities.Load() != 3 || !tc.standing && a.used.Load() != 1 {
						t.Error("write before preflight or Use")
					}
					if tc.name == "write exit" {
						status = 4
					}
				default:
					t.Errorf("unexpected command %q", msg.Command)
					return
				}
				if stdout != "" {
					_, _ = ch.Write([]byte(stdout))
				}
				if stderr != "" {
					_, _ = ch.Stderr().Write([]byte(stderr))
				}
				if tc.name == "no status" && strings.Contains(msg.Command, "--verify") {
					return
				}
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
			})
			server := object{
				"name": "default", "username": "fixture", "host": entry.Host, "port": entry.Port,
				"privateKey": entry.PrivateKey, "hostKeyFingerprint": entry.HostKeyFingerprints,
				"writable": true, "writeUnits": []string{}, "writeRoots": []string{},
				"writeAllow": []string{"sgdisk"}, "disks": []string{testDisk},
			}
			if tc.standing {
				server["writeRuns"] = []registry.WriteRun{{Command: "sgdisk", Effect: 2, Options: []string{"--new", "--typecode"}, Args: []string{"1:2048:4095", "1:EF00", testDisk}}}
			}
			raw, _ := json.Marshal([]object{server})
			reg, err := testSite(t).ParseJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			opts := config.Defaults()
			opts.CommandMaxOutputBytes = 4096
			client, err := sshclient.New(opts)
			if err != nil {
				t.Fatal(err)
			}
			tools, err := testGateway(t, reg, client, opts, false, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := tools.EnableApprovals(a, testIdentity); err != nil {
				t.Fatal(err)
			}
			p := &Publisher{queue: make(chan brokerEvent, 8)}
			tools.SetWritePublisher(p)
			done := make(chan struct{})
			var completion object
			go func() {
				defer close(done)
				for e := range p.queue {
					switch x := e.(type) {
					case writeIntent:
						intent.Store(true)
						x.ready <- true
					case writeCompletion:
						completion = x.data
						x.ready <- true
					}
				}
			}()
			t.Cleanup(func() { close(p.queue); <-done })
			args := object{"cmd": command}
			var id string
			if !tc.standing {
				id = approve(t, tools, a, testCaller, "default", command, deletePartition)
				args = approvedArgs(id, 0, command)
			}
			out := callApproved(t, tools, args)
			if !intent.Load() || completion == nil || out["ok"] != (!tc.stopped && !tc.failed) {
				t.Fatal(out, completion)
			}
			if tc.stopped {
				if out["outcome"] != outcomeNotStarted || completion["outcome"] != outcomeNotStarted || !tc.standing && out["approval_state"] != approvalUnspent || writes.Load() != 0 || a.asked.Load() != 0 {
					t.Fatal(out, completion, writes.Load(), a.asked.Load())
				}
				return
			}
			if writes.Load() != 1 || prints.Load() != 2 || verifies.Load() != 2 || tc.standing && a.asked.Load() != 0 || !tc.standing && a.used.Load() != 1 {
				t.Fatal(out, writes.Load(), prints.Load(), verifies.Load())
			}
			if tc.failed && tc.name != "write exit" {
				if completion["disk_check"] != "unconfirmed" || out["exitCode"] != float64(0) || out["outcome"] != outcomeExited {
					t.Fatal(out, completion)
				}
			} else if completion["disk_check"] != "confirmed" {
				t.Fatal(completion)
			}
			if !tc.standing {
				next := 1
				_, err := tools.lookupStep(t.Context(), arguments{identity: testCaller, arrived: time.Now(), text: map[string]*string{"approvalId": &id}, number: map[string]*int{"seq_index": &next}})
				if tc.failed && err != errStepBlocked || !tc.failed && err != nil {
					t.Fatal("next step", err)
				}
			}
		})
	}
}

func TestDiskCheckCannotBeSkipped(t *testing.T) {
	for _, checks := range [][]v.Check{nil, {{Path: testDisk, Disk: true}}, {{Path: testDisk, Disk: true}, {Path: testDisk, Disk: true}}} {
		d := decision{q: v.Request{Server: v.Server{Disks: []string{testDisk}}, Command: addPartition}, Answer: v.Answer{Checks: checks}}
		if w := diskFor(d); w == nil || w.preflight(nil) {
			t.Fatal("absent reader or check allowed a write")
		}
	}
}
