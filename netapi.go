/*
 * ZAnnotate Copyright 2026 Regents of the University of Michigan
 *
 * Licensed under the Apache License, Version 2.0 (the "License"); you may not
 * use this file except in compliance with the License. You may obtain a copy
 * of the License at http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
 * implied. See the License for the specific language governing
 * permissions and limitations under the License.
 */

package zannotate

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"

	log "github.com/sirupsen/logrus"
)

// This module annotates IP addresses with NetAPI's list of addresses that attacked its honeypot sensors in the last
// 48 hours, using a local copy of the list in JSON Lines format (one object per address).
// See https://netapi.com/compromised-ips/ for more info on the data.

// NetAPIThreat is one type of attack that was seen from an address
type NetAPIThreat struct {
	Type      string   `json:"type"`           // Identifier of the attack type, e.g. "ms17-010-exploit"
	Name      string   `json:"name,omitempty"` // Human-readable name of the attack type
	Family    string   `json:"family,omitempty"`
	CVE       string   `json:"cve,omitempty"`   // CVE the attack tries to exploit (if any)
	MITRE     []string `json:"mitre,omitempty"` // MITRE ATT&CK technique IDs
	FirstSeen string   `json:"first,omitempty"`
	LastSeen  string   `json:"last,omitempty"`
	Days      int      `json:"days,omitempty"` // Number of days on which the address used this attack
}

// NetAPIOutput holds what is known about an address. All fields are empty if the address is not in the list.
type NetAPIOutput struct {
	FirstSeen string         `json:"first_seen,omitempty"`
	LastSeen  string         `json:"last_seen,omitempty"`
	Country   string         `json:"country,omitempty"` // ISO 3166-1 alpha-2 code
	ASN       uint32         `json:"asn,omitempty"`
	ASName    string         `json:"as_name,omitempty"`
	Sensors   int            `json:"sensors,omitempty"`    // Number of sensors the address attacked
	TopThreat string         `json:"top_threat,omitempty"` // Main attack type of the address
	Threats   []NetAPIThreat `json:"threats,omitempty"`
}

type NetAPIAnnotatorFactory struct {
	BasePluginConf
	DBPath string // path to the .jsonl file
	ips    map[netip.Addr]*NetAPIOutput
}

// NetAPI Annotator Factory (Global)

func (a *NetAPIAnnotatorFactory) MakeAnnotator(i int) Annotator {
	var v NetAPIAnnotator
	v.Factory = a
	v.Id = i
	return &v
}

func (a *NetAPIAnnotatorFactory) Initialize(_ *GlobalConf) error {
	if len(a.DBPath) == 0 {
		return errors.New("netapi database path is required when netapi annotator is enabled, use --netapi-database")
	}
	f, err := os.Open(a.DBPath)
	if err != nil {
		return fmt.Errorf("unable to open netapi database at %s: %w", a.DBPath, err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			log.Errorf("unable to close netapi database at %s: %v", a.DBPath, err)
		}
	}()
	a.ips = make(map[netip.Addr]*NetAPIOutput)
	decoder := json.NewDecoder(f)
	for n := 1; ; n++ {
		var record struct {
			IP netip.Addr `json:"ip"`
			NetAPIOutput
		}
		err := decoder.Decode(&record)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("unable to read record %d of netapi database at %s: %w", n, a.DBPath, err)
		}
		if !record.IP.IsValid() {
			return fmt.Errorf("record %d of netapi database at %s has no IP address", n, a.DBPath)
		}
		a.ips[record.IP.Unmap()] = &record.NetAPIOutput
	}
	if len(a.ips) == 0 {
		return fmt.Errorf("netapi database at %s contains no IP addresses", a.DBPath)
	}
	return nil
}

func (a *NetAPIAnnotatorFactory) GetWorkers() int {
	return a.Threads
}

func (a *NetAPIAnnotatorFactory) Close() error {
	return nil
}

func (a *NetAPIAnnotatorFactory) IsEnabled() bool {
	return a.Enabled
}

func (a *NetAPIAnnotatorFactory) GroupName() string { return "NetAPI" }

func (a *NetAPIAnnotatorFactory) AddFlags(flags *flag.FlagSet) {
	flags.BoolVar(&a.Enabled, "netapi", false, "annotate with attacks on NetAPI's honeypots in the last 48 hours")
	flags.StringVar(&a.DBPath, "netapi-database", "", "path to NetAPI compromised IPs .jsonl file")
	flags.IntVar(&a.Threads, "netapi-threads", 2, "how many enrichment threads to use")
}

// NetAPI Annotator (Per-Worker)

type NetAPIAnnotator struct {
	Factory *NetAPIAnnotatorFactory
	Id      int
}

func (a *NetAPIAnnotator) Initialize() error {
	return nil
}

func (a *NetAPIAnnotator) GetFieldName() string {
	return "netapi"
}

// Annotate looks the given IP address up in the list loaded into memory.
// If the address is not in the list, the result has no fields.
func (a *NetAPIAnnotator) Annotate(ip net.IP) interface{} {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		log.Debugf("unable to convert IP %s to address", ip)
		return nil
	}
	if out, listed := a.Factory.ips[addr.Unmap()]; listed {
		return out
	}
	return &NetAPIOutput{}
}

func (a *NetAPIAnnotator) Close() error {
	return nil
}

func init() {
	RegisterAnnotator(new(NetAPIAnnotatorFactory))
}
