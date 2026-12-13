package network

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/service/network/openconnect"
)

var updateKeyfile = flag.Bool("update-keyfile", false, "rewrite "+keyfileContractPath+" from the profile builder")

const keyfileContractPath = "openconnect-keyfile.json"

type keyfileKeys struct {
	Gateway  string `json:"gateway"`
	Protocol string `json:"protocol"`
	Username string `json:"username"`
	SSO      string `json:"sso"`
}

type keyfileContract struct {
	Protocols []string                     `json:"protocols"`
	Keys      keyfileKeys                  `json:"keys"`
	SSOOn     string                       `json:"ssoOn"`
	Keyfile   map[string]map[string]string `json:"keyfile"`
}

func currentKeyfileContract(t *testing.T) keyfileContract {
	t.Helper()
	var protocols []string
	for _, p := range openconnect.Protocols {
		if openconnect.SignsInNatively(p.Value) {
			protocols = append(protocols, p.Value)
		}
	}
	return keyfileContract{
		Protocols: protocols,
		Keys: keyfileKeys{
			Gateway:  "gateway",
			Protocol: "protocol",
			Username: openconnect.UsernameKey,
			SSO:      openconnect.SSOKey,
		},
		SSOOn:   "yes",
		Keyfile: keyfileSections(t, BuildProfile(VPNInput{Kind: openconnect.ServiceType, Name: ""}, "")),
	}
}

func keyfileSections(t *testing.T, dict ConnectionDict) map[string]map[string]string {
	t.Helper()
	sections := map[string]map[string]string{}
	for name, settings := range dict {
		section := map[string]string{}
		for key, variant := range settings {
			switch value := variant.Value().(type) {
			case string:
				if value != "" {
					section[key] = value
				}
			case bool:
				section[key] = strconv.FormatBool(value)
			case map[string]string:
				maps.Copy(section, value)
			default:
				t.Fatalf("%s.%s is a %T, which a keyfile line cannot carry", name, key, value)
			}
		}
		sections[name] = section
	}
	return sections
}

func marshalKeyfileContract(t *testing.T, c keyfileContract) []byte {
	t.Helper()
	out, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		t.Fatalf("marshalling the keyfile contract: %v", err)
	}
	return append(out, '\n')
}

func TestTheCommittedKeyfileContractIsWhatTheProfileBuilderWrites(t *testing.T) {
	want := marshalKeyfileContract(t, currentKeyfileContract(t))
	if *updateKeyfile {
		if err := os.WriteFile(keyfileContractPath, want, 0o644); err != nil {
			t.Fatalf("writing %s: %v", keyfileContractPath, err)
		}
	}
	got, err := os.ReadFile(keyfileContractPath)
	if err != nil {
		t.Fatalf("reading %s: %v", keyfileContractPath, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date: run `go test ./desktop/service/network -run %s -update-keyfile`\ngot:\n%s\nwant:\n%s",
			keyfileContractPath, t.Name(), got, want)
	}
}

func TestTheKeyfileContractCarriesTheSecretFlagsThatSendEverySignInToTheAgent(t *testing.T) {
	vpn := currentKeyfileContract(t).Keyfile["vpn"]
	for _, key := range openconnectEphemeral {
		if got := vpn[key+"-flags"]; got != notSaved {
			t.Errorf("%s-flags = %q, want %q (never saved, always asked)", key, got, notSaved)
		}
	}
	if vpn["service-type"] != openconnect.ServiceType || vpn["persistent"] != "true" {
		t.Errorf("vpn = %v", vpn)
	}
	if got := currentKeyfileContract(t).Keyfile["connection"]["autoconnect"]; got != "false" {
		t.Errorf("connection.autoconnect = %q, want false", got)
	}
}

func TestTheKeyfileContractNamesEveryKeyOfTheOpenConnectForm(t *testing.T) {
	keys := currentKeyfileContract(t).Keys
	named := []string{keys.Gateway, keys.Protocol, keys.Username, keys.SSO}
	var form []string
	for _, f := range fieldsForPlugin(openconnect.ServiceType) {
		form = append(form, f.Key)
	}
	slices.Sort(named)
	slices.Sort(form)
	if !slices.Equal(named, form) {
		t.Fatalf("the contract names %v, the form asks for %v", named, form)
	}
}

func TestAProfileWrittenWithTheContractKeysIsOneTheAgentSignsInTo(t *testing.T) {
	c := currentKeyfileContract(t)
	for _, protocol := range c.Protocols {
		t.Run(protocol, func(t *testing.T) {
			dict := BuildProfile(VPNInput{Kind: openconnect.ServiceType, Name: "work", Values: map[string]string{
				c.Keys.Gateway:  "vpn.example.com",
				c.Keys.Protocol: protocol,
				c.Keys.Username: `DOMAIN\me`,
				c.Keys.SSO:      c.SSOOn,
			}}, "uuid-1")
			got, ok := openconnect.ProfileFrom(dict, "uuid-1", "work")
			if !ok {
				t.Fatal("the agent does not read it as an openconnect profile")
			}
			want := openconnect.Profile{UUID: "uuid-1", Name: "work", Gateway: "vpn.example.com", Protocol: protocol, Username: `DOMAIN\me`, SSO: true}
			if got != want {
				t.Fatalf("the agent reads %+v, want %+v", got, want)
			}
			if !openconnect.IsSupported(got) {
				t.Fatalf("the agent does not sign in to %+v", got)
			}
		})
	}
}

func TestAProfileOnAProtocolOutsideTheContractIsOneTheAgentLeavesAlone(t *testing.T) {
	c := currentKeyfileContract(t)
	for _, protocol := range []string{"ssh", "openvpn", "GP"} {
		t.Run(fmt.Sprintf("%q", protocol), func(t *testing.T) {
			if slices.Contains(c.Protocols, protocol) {
				t.Fatalf("the contract lists %q", protocol)
			}
			dict := BuildProfile(VPNInput{Kind: openconnect.ServiceType, Name: "work", Values: map[string]string{
				c.Keys.Gateway:  "vpn.example.com",
				c.Keys.Protocol: protocol,
			}}, "uuid-1")
			got, ok := openconnect.ProfileFrom(dict, "uuid-1", "work")
			if !ok {
				t.Fatal("the agent does not read it as an openconnect profile")
			}
			if openconnect.IsSupported(got) {
				t.Fatalf("the agent claims to sign in to %+v", got)
			}
		})
	}
}
