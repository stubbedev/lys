package config

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
)

const aiBackendConfigYAML = `launcher:
  search:
    ai:
      backend: agent
      backends:
        agent:
          kind: command
          command: harness
          args: [serve, --stdio]
          working-dir: /tmp
          timeout-seconds: 20
        quiet:
          kind: socket
          socket: /run/agent.sock
        peer:
          kind: peer
          peer: /run/harness/peers/1.json
`

func TestAIBackendRegistryRoundTripsThroughTheConfig(t *testing.T) {
	cfg := loadAIConfig(t, aiBackendConfigYAML)
	ai := cfg.Launcher.Search.AI
	if got := ai.BackendIDs(); !slices.Equal(got, []string{"agent", "peer", "quiet"}) {
		t.Fatalf("backend ids = %v", got)
	}
	agent, ok := ai.BackendByID("agent")
	if !ok || agent.Kind != BackendCommand || agent.Command != "harness" || !slices.Equal(agent.Args, []string{"serve", "--stdio"}) || agent.WorkingDir != "/tmp" || agent.TimeoutSeconds != 20 {
		t.Fatalf("agent = %+v %v", agent, ok)
	}
	if quiet, ok := ai.BackendByID("quiet"); !ok || quiet.Kind != BackendSocket || quiet.Socket != "/run/agent.sock" {
		t.Errorf("quiet = %+v %v", quiet, ok)
	}
	if peer, ok := ai.BackendByID("peer"); !ok || peer.Kind != BackendPeer || peer.Peer != "/run/harness/peers/1.json" {
		t.Errorf("peer = %+v %v", peer, ok)
	}
	if err := ai.Validate(); err != nil {
		t.Errorf("valid backend config refused: %v", err)
	}
	marshaled := ai.Backends.MarshalConfig()
	raw, err := json.Marshal(marshaled)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"agent"`, `"command":"harness"`, `"args":["serve","--stdio"]`, `"quiet"`, `"peer"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("marshaled backends %s lack %s", raw, want)
		}
	}
}

func TestAIBackendUnmarshalRejectsMalformedEntries(t *testing.T) {
	var list AIBackendList
	if err := list.UnmarshalConfig("not a backend table"); err == nil {
		t.Error("a string decoded as a backend registry")
	}
	if err := list.UnmarshalConfig(map[string]any{"agent": map[string]any{"kind": "command", "args": 3}}); err == nil {
		t.Error("an argument list of the wrong type decoded")
	}
	var decoded AIBackendList
	if err := decoded.UnmarshalConfig(map[string]any{
		"agent": map[string]any{"kind": "command", "command": "harness", "args": []any{"serve"}, "timeout-seconds": int64(5)},
	}); err != nil {
		t.Fatalf("UnmarshalConfig: %v", err)
	}
	if len(decoded) != 1 || decoded[0].Name != "agent" || decoded[0].Kind != BackendCommand || decoded[0].TimeoutSeconds != 5 || !slices.Equal(decoded[0].Args, []string{"serve"}) {
		t.Errorf("decoded backends = %+v", decoded)
	}
}

func TestAIBackendValidationChecksEveryConnectionDetail(t *testing.T) {
	valid := LauncherAIBackend{Name: "agent", Kind: BackendCommand, Command: "harness"}
	cases := map[string]struct {
		id string
		b  LauncherAIBackend
	}{
		"empty id":        {" ", valid},
		"padded id":       {" agent ", valid},
		"slash in id":     {"a/b", valid},
		"missing kind":    {"agent", LauncherAIBackend{}},
		"unknown kind":    {"agent", LauncherAIBackend{Kind: "mystery"}},
		"command missing": {"agent", LauncherAIBackend{Kind: BackendCommand}},
		"socket missing":  {"agent", LauncherAIBackend{Kind: BackendSocket}},
		"peer missing":    {"agent", LauncherAIBackend{Kind: BackendPeer}},
		"newline in args": {"agent", LauncherAIBackend{Kind: BackendCommand, Command: "harness", Args: []string{"a\nb"}}},
		"newline command": {"agent", LauncherAIBackend{Kind: BackendCommand, Command: "har\ness"}},
		"newline socket":  {"agent", LauncherAIBackend{Kind: BackendSocket, Socket: "/run/a\nb"}},
		"newline peer":    {"agent", LauncherAIBackend{Kind: BackendPeer, Peer: "/run/a\nb"}},
		"newline workdir": {"agent", LauncherAIBackend{Kind: BackendCommand, Command: "harness", WorkingDir: "/tmp\na"}},
	}
	if err := valid.Validate(valid.Name); err != nil {
		t.Fatalf("valid backend refused: %v", err)
	}
	if err := (LauncherAIBackend{Name: "harness", Kind: BackendHarness}).Validate("harness"); err != nil {
		t.Errorf("harness backend refused: %v", err)
	}
	for name, tc := range cases {
		if err := tc.b.Validate(tc.id); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestAIConfigValidationChecksBackendsAndDefaults(t *testing.T) {
	backend := LauncherAIBackend{Name: "agent", Kind: BackendCommand, Command: "harness"}
	cfg := LauncherAIConfig{Backends: AIBackendList{backend}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("backend without a provider refused: %v", err)
	}
	cfg.Backend = "missing"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "default backend") {
		t.Errorf("missing default backend err = %v, want it named", err)
	}
	cfg = LauncherAIConfig{Provider: "agent", Backends: AIBackendList{backend}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("provider naming a configured backend refused: %v", err)
	}
	cfg.Backend = "agent"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "default provider") {
		t.Errorf("backend id in provider with an explicit backend err = %v, want it refused", err)
	}
	cfg = LauncherAIConfig{Provider: "missing"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "default provider") {
		t.Errorf("missing default provider err = %v, want it named", err)
	}
}

func TestAIBackendHarnessKindDecodes(t *testing.T) {
	cfg := loadAIConfig(t, `launcher:
  search:
    ai:
      backend: harness
      backends:
        harness:
          kind: harness
          working-dir: /tmp
`)
	backend, ok := cfg.Launcher.Search.AI.BackendByID("harness")
	if !ok || backend.Kind != BackendHarness || backend.WorkingDir != "/tmp" {
		t.Fatalf("harness backend = %+v %v", backend, ok)
	}
	if err := cfg.Launcher.Search.AI.Validate(); err != nil {
		t.Errorf("harness config refused: %v", err)
	}
}

func TestAIBackendConfigSchemaDocumentsTheRegistry(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(GenerateSchema(settingslocale.English)), &doc); err != nil {
		t.Fatal(err)
	}
	defs := doc["$defs"].(map[string]any)
	ai := defs["LauncherAIConfig"].(map[string]any)
	props := ai["properties"].(map[string]any)
	for _, key := range []string{"backend", "backends"} {
		if _, ok := props[key]; !ok {
			t.Errorf("LauncherAIConfig lacks %q", key)
		}
	}
	backends := props["backends"].(map[string]any)
	mapDef := defs["AIBackendList"].(map[string]any)
	if mapDef["type"] != "object" || mapDef["additionalProperties"] == nil || backends["$ref"] == nil {
		t.Errorf("backends schema = %#v / %#v, want an object keyed by id", backends, mapDef)
	}
	backend := defs["LauncherAIBackend"].(map[string]any)
	bprops := backend["properties"].(map[string]any)
	for _, key := range []string{"kind", "command", "args", "socket", "peer", "working-dir", "timeout-seconds"} {
		if _, ok := bprops[key]; !ok {
			t.Errorf("LauncherAIBackend lacks %q", key)
		}
	}
	for _, secret := range []string{"api-key", "token", "password"} {
		if _, ok := bprops[secret]; ok {
			t.Errorf("the backend schema carries a plaintext %q field", secret)
		}
	}
	enum := defs["LauncherBackendKind"].(map[string]any)
	raw, _ := json.Marshal(enum)
	for _, want := range []string{`"command"`, `"socket"`, `"peer"`, `"harness"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("backend kind schema %s lacks %s", raw, want)
		}
	}
}
