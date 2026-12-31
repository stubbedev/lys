package model

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stubbedev/lys/agents/internal/tui/commands"
	"github.com/stubbedev/lys/agents/internal/tui/common"
	"github.com/stubbedev/lys/agents/internal/tui/config"
	"github.com/stubbedev/lys/agents/internal/tui/skills"
	uistyles "github.com/stubbedev/lys/agents/internal/tui/styles"
)

func TestSkillStatusItemsIncludesDiscoveredSkills(t *testing.T) {
	t.Parallel()

	st := uistyles.CharmtonePantera()
	ui := &UI{
		com: &common.Common{Styles: &st},
		skillStates: []*skills.SkillState{
			{Name: "go-doc", Path: "/tmp/go-doc/SKILL.md", State: skills.StateNormal},
		},
	}

	items := ui.skillStatusItems()
	require.NotEmpty(t, items)

	var hasGoDoc bool
	for _, item := range items {
		if item.title == st.Resource.Name.Render("go-doc") {
			hasGoDoc = true
			break
		}
	}
	require.True(t, hasGoDoc)
}

func TestSkillStatusItemsExcludesDisabledSkills(t *testing.T) {
	t.Parallel()

	st := uistyles.CharmtonePantera()
	ui := &UI{
		com: &common.Common{
			Styles:    &st,
			Workspace: &testWorkspace{cfg: &config.Config{Options: &config.Options{DisabledSkills: []string{"go-doc", "lys-config"}}}},
		},
		skillStates: []*skills.SkillState{
			{Name: "go-doc", Path: "/tmp/go-doc/SKILL.md", State: skills.StateNormal},
		},
	}

	items := ui.skillStatusItems()

	for _, item := range items {
		require.NotEqual(t, "go-doc", item.name)
		require.NotEqual(t, "lys-config", item.name)
	}
}

func TestRunningASkillSendsItWithItsArguments(t *testing.T) {
	t.Parallel()

	skill := commands.CustomCommand{Name: "review", Content: "Review " + commands.ArgumentsPlaceholder + "."}
	msg := newBusyUI(&countingWorkspace{ready: true}).runCustomCommand(skill, commands.Args{Raw: "the diff"})()
	require.Equal(t, sendMessageMsg{Name: "review", Content: "Review the diff."}, msg)
}
