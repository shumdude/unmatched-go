package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"unmatched-go/backend/content"
	"unmatched-go/backend/engine"
)

type scriptStep struct {
	PlayerID string              `json:"playerId"`
	Action   engine.PlayerAction `json:"action"`
}

func main() {
	scriptPath := flag.String("script", "", "path to a JSON array of scripted actions")
	catalogPath := flag.String("catalog", "", "optional path to a catalog JSON file; defaults to the embedded demo catalog")
	flag.Parse()

	catalog := content.DemoCatalog()
	if *catalogPath != "" {
		loaded, err := content.LoadCatalog(*catalogPath)
		if err != nil {
			exitErr(err)
		}
		catalog = loaded
	}
	rules, err := engine.New(catalog)
	if err != nil {
		exitErr(err)
	}
	state, err := rules.CreateMatch(engine.CreateMatchRequest{
		MatchID:           "demo-match",
		BattlefieldID:     "demo-sanctum",
		PreserveDeckOrder: true,
		Players: []engine.MatchPlayerSetup{
			{ID: "p1", HeroID: "spider-man"},
			{ID: "p2", HeroID: "she-hulk"},
		},
	})
	if err != nil {
		exitErr(err)
	}
	if *scriptPath != "" {
		steps, err := loadScript(*scriptPath)
		if err != nil {
			exitErr(err)
		}
		for _, step := range steps {
			state, err = rules.SubmitAction(state, step.PlayerID, step.Action)
			if err != nil {
				exitErr(err)
			}
		}
	}
	printSnapshot(rules, state)
}

func loadScript(path string) ([]scriptStep, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var steps []scriptStep
	if err := json.Unmarshal(payload, &steps); err != nil {
		return nil, err
	}
	return steps, nil
}

func printSnapshot(rules *engine.Engine, state engine.MatchState) {
	snapshot := struct {
		P1State   engine.PublicState    `json:"p1State"`
		P1Actions []engine.ActionOption `json:"p1Actions"`
		P2State   engine.PublicState    `json:"p2State"`
		P2Actions []engine.ActionOption `json:"p2Actions"`
	}{
		P1State:   rules.GetPublicState(state, "p1"),
		P1Actions: rules.ListAvailableActions(state, "p1"),
		P2State:   rules.GetPublicState(state, "p2"),
		P2Actions: rules.ListAvailableActions(state, "p2"),
	}
	encoded, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		exitErr(err)
	}
	fmt.Println(string(encoded))
}

func exitErr(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
