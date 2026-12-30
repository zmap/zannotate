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
	"net"
	"os"
	"path/filepath"
	"testing"
)

// Two records in the format of the list, with addresses from the documentation ranges. The second one has the null
// values the list uses for an unknown country, unknown ASN, and an attack without a CVE.
const netAPITestList = `{"ip":"192.0.2.1","category":"A","top_threat":"ms17-010-exploit","first_seen":"2026-12-28T02:44:39Z","last_seen":"2026-12-28T02:47:15Z","country":"TH","asn":64496,"as_name":"Example Network","sensors":2,"threats":[{"type":"ms17-010-exploit","name":"EternalBlue (MS17-010) exploit","family":"service-exploit","cve":"CVE-2017-0144","mitre":["T1210","T1190"],"first":"2026-12-28T02:44:39Z","last":"2026-12-28T02:47:15Z","days":1}]}
{"ip":"198.51.100.7","category":"B","top_threat":"ssh-bruteforce","first_seen":"2026-12-27T10:00:00Z","last_seen":"2026-12-28T10:00:00Z","country":null,"asn":null,"as_name":null,"sensors":1,"threats":[{"type":"ssh-bruteforce","name":"SSH password guessing","family":"credential-attack","cve":null,"mitre":["T1110.001"],"first":"2026-12-27T10:00:00Z","last":"2026-12-28T10:00:00Z","days":2}]}
`

func writeNetAPIList(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "netapi.jsonl")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("unable to write test list: %v", err)
	}
	return path
}

// TestNetAPIAnnotator checks the JSON output for addresses that are and are not in the list
func TestNetAPIAnnotator(t *testing.T) {
	factory := &NetAPIAnnotatorFactory{DBPath: writeNetAPIList(t, netAPITestList)}
	if err := factory.Initialize(nil); err != nil {
		t.Fatalf("Error initializing netapi annotator factory: %v", err)
	}
	a := factory.MakeAnnotator(0).(*NetAPIAnnotator)
	if err := a.Initialize(); err != nil {
		t.Fatalf("Error initializing netapi annotator: %v", err)
	}

	first := `{"first_seen":"2026-12-28T02:44:39Z","last_seen":"2026-12-28T02:47:15Z","country":"TH","asn":64496,"as_name":"Example Network","sensors":2,"top_threat":"ms17-010-exploit","threats":[{"type":"ms17-010-exploit","name":"EternalBlue (MS17-010) exploit","family":"service-exploit","cve":"CVE-2017-0144","mitre":["T1210","T1190"],"first":"2026-12-28T02:44:39Z","last":"2026-12-28T02:47:15Z","days":1}]}`
	second := `{"first_seen":"2026-12-27T10:00:00Z","last_seen":"2026-12-28T10:00:00Z","sensors":1,"top_threat":"ssh-bruteforce","threats":[{"type":"ssh-bruteforce","name":"SSH password guessing","family":"credential-attack","mitre":["T1110.001"],"first":"2026-12-27T10:00:00Z","last":"2026-12-28T10:00:00Z","days":2}]}`
	tests := map[string]string{
		"192.0.2.1":        first,
		"::ffff:192.0.2.1": first,
		"198.51.100.7":     second,
		"192.0.2.2":        `{}`,
		"2001:db8::1":      `{}`,
	}
	for ip, expected := range tests {
		actual, err := json.Marshal(a.Annotate(net.ParseIP(ip)))
		if err != nil {
			t.Fatalf("%s: unable to encode annotation: %v", ip, err)
		}
		if string(actual) != expected {
			t.Errorf("%s: expected %s, got %s", ip, expected, actual)
		}
	}
	if res := a.Annotate(nil); res != nil {
		t.Errorf("invalid IP: expected no annotation, got %v", res)
	}
}

// TestNetAPIAnnotatorBadDatabase checks that unusable list files are refused at startup
func TestNetAPIAnnotatorBadDatabase(t *testing.T) {
	paths := map[string]string{
		"no path":         "",
		"missing file":    filepath.Join(t.TempDir(), "missing.jsonl"),
		"empty file":      writeNetAPIList(t, ""),
		"plain text list": writeNetAPIList(t, "192.0.2.1\n"),
		"not a list":      writeNetAPIList(t, "<html>\n"),
		"no IP address":   writeNetAPIList(t, "{\"country\":\"TH\"}\n"),
		"bad IP address":  writeNetAPIList(t, "{\"ip\":\"192.0.2\"}\n"),
		"truncated file":  writeNetAPIList(t, netAPITestList[:len(netAPITestList)-40]),
	}
	for name, path := range paths {
		factory := &NetAPIAnnotatorFactory{DBPath: path}
		if err := factory.Initialize(nil); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
