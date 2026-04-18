package engine

type MatchStatus string

const (
	MatchStatusActive MatchStatus = "active"
	MatchStatusOver   MatchStatus = "over"
)

type TurnStage string

const (
	TurnStageStartTurn      TurnStage = "start_turn"
	TurnStageMain           TurnStage = "main"
	TurnStageAwaitDefense   TurnStage = "await_defense"
	TurnStageCleanupDiscard TurnStage = "cleanup_discard"
)

type ActionKind string

const (
	ActionKindStartTurnAbility ActionKind = "start_turn_ability"
	ActionKindManeuver         ActionKind = "maneuver"
	ActionKindScheme           ActionKind = "scheme"
	ActionKindAttack           ActionKind = "attack"
	ActionKindDefend           ActionKind = "defend"
	ActionKindCleanupDiscard   ActionKind = "cleanup_discard"
)

type AttackType string

const (
	AttackTypeMelee  AttackType = "melee"
	AttackTypeRanged AttackType = "ranged"
)

type CardType string

const (
	CardTypeAttack    CardType = "attack"
	CardTypeDefense   CardType = "defense"
	CardTypeVersatile CardType = "versatile"
	CardTypeScheme    CardType = "scheme"
)

type EffectTiming string

const (
	EffectTimingResolve      EffectTiming = "resolve"
	EffectTimingImmediately  EffectTiming = "immediately"
	EffectTimingDuringCombat EffectTiming = "during_combat"
	EffectTimingAfterCombat  EffectTiming = "after_combat"
)

type Catalog struct {
	ID           string                           `json:"id"`
	Heroes       map[string]HeroDefinition        `json:"heroes"`
	Cards        map[string]CardDefinition        `json:"cards"`
	Decks        map[string][]string              `json:"decks"`
	Battlefields map[string]BattlefieldDefinition `json:"battlefields"`
}

type HeroDefinition struct {
	ID         string               `json:"id"`
	Name       string               `json:"name"`
	AttackType AttackType           `json:"attackType"`
	Move       int                  `json:"move"`
	Health     int                  `json:"health"`
	Ability    string               `json:"ability"`
	Sidekicks  []SidekickDefinition `json:"sidekicks,omitempty"`
}

type SidekickDefinition struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	AttackType AttackType `json:"attackType"`
	Health     int        `json:"health"`
	Count      int        `json:"count,omitempty"`
}

type CardDefinition struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Type            CardType           `json:"type"`
	AllowedFighters []string           `json:"allowedFighters"`
	Value           int                `json:"value"`
	Boost           int                `json:"boost"`
	Effects         []EffectDefinition `json:"effects,omitempty"`
}

type EffectDefinition struct {
	Timing    EffectTiming `json:"timing"`
	Handler   string       `json:"handler"`
	Value     int          `json:"value,omitempty"`
	Threshold int          `json:"threshold,omitempty"`
	FighterID string       `json:"fighterId,omitempty"`
}

type BattlefieldDefinition struct {
	ID             string                     `json:"id"`
	Name           string                     `json:"name"`
	StartingSpaces [2]string                  `json:"startingSpaces"`
	Spaces         map[string]SpaceDefinition `json:"spaces"`
}

type SpaceDefinition struct {
	ID       string   `json:"id"`
	Zones    []string `json:"zones"`
	Adjacent []string `json:"adjacent"`
}

type CreateMatchRequest struct {
	MatchID           string             `json:"matchId"`
	BattlefieldID     string             `json:"battlefieldId"`
	Players           []MatchPlayerSetup `json:"players"`
	Seed              int64              `json:"seed"`
	PreserveDeckOrder bool               `json:"preserveDeckOrder"`
}

type MatchPlayerSetup struct {
	ID     string `json:"id"`
	HeroID string `json:"heroId"`
}

type MatchState struct {
	ID             string                  `json:"id"`
	StateVersion   int                     `json:"stateVersion"`
	CatalogID      string                  `json:"catalogId"`
	Status         MatchStatus             `json:"status"`
	Battlefield    BattlefieldDefinition   `json:"battlefield"`
	PlayerOrder    []string                `json:"playerOrder"`
	Players        map[string]PlayerState  `json:"players"`
	Fighters       map[string]FighterState `json:"fighters"`
	Turn           TurnState               `json:"turn"`
	PendingAttack  *PendingAttack          `json:"pendingAttack,omitempty"`
	Random         RandomState             `json:"random"`
	EventLog       []Event                 `json:"eventLog"`
	WinnerPlayerID string                  `json:"winnerPlayerId,omitempty"`
}

type PlayerState struct {
	ID            string   `json:"id"`
	HeroID        string   `json:"heroId"`
	HeroFighterID string   `json:"heroFighterId"`
	Deck          []string `json:"deck"`
	Hand          []string `json:"hand"`
	Discard       []string `json:"discard"`
	FighterIDs    []string `json:"fighterIds"`
}

type FighterState struct {
	ID          string     `json:"id"`
	PlayerID    string     `json:"playerId"`
	HeroID      string     `json:"heroId"`
	CharacterID string     `json:"characterId"`
	Name        string     `json:"name"`
	IsHero      bool       `json:"isHero"`
	AttackType  AttackType `json:"attackType"`
	Move        int        `json:"move"`
	Health      int        `json:"health"`
	MaxHealth   int        `json:"maxHealth"`
	Position    string     `json:"position"`
	Defeated    bool       `json:"defeated"`
}

type TurnState struct {
	Number               int               `json:"number"`
	ActivePlayerID       string            `json:"activePlayerId"`
	ActionsRemaining     int               `json:"actionsRemaining"`
	Stage                TurnStage         `json:"stage"`
	StartOfTurnPositions map[string]string `json:"startOfTurnPositions"`
	StartTurnResolved    bool              `json:"startTurnResolved"`
	AttackBonuses        map[string]int    `json:"attackBonuses"`
	CannotLeave          map[string]bool   `json:"cannotLeave"`
}

type PendingAttack struct {
	AttackingPlayerID string `json:"attackingPlayerId"`
	DefendingPlayerID string `json:"defendingPlayerId"`
	AttackerFighterID string `json:"attackerFighterId"`
	DefenderFighterID string `json:"defenderFighterId"`
	AttackCardID      string `json:"attackCardId"`
	AnnouncedValue    int    `json:"announcedValue,omitempty"`
	PostCombatSpaceID string `json:"postCombatSpaceId,omitempty"`
}

type RandomState struct {
	State uint64 `json:"state"`
}

type Event struct {
	Index    int            `json:"index"`
	Type     string         `json:"type"`
	PlayerID string         `json:"playerId,omitempty"`
	Payload  map[string]any `json:"payload,omitempty"`
}

type PlayerAction struct {
	Kind              ActionKind        `json:"kind"`
	FighterID         string            `json:"fighterId,omitempty"`
	CardID            string            `json:"cardId,omitempty"`
	CardIDs           []string          `json:"cardIds,omitempty"`
	TargetFighterID   string            `json:"targetFighterId,omitempty"`
	Movements         []FighterMovement `json:"movements,omitempty"`
	BoostCardID       string            `json:"boostCardId,omitempty"`
	PostCombatSpaceID string            `json:"postCombatSpaceId,omitempty"`
	Decline           bool              `json:"decline,omitempty"`
}

type FighterMovement struct {
	FighterID string   `json:"fighterId"`
	Path      []string `json:"path"`
}

type ActionOption struct {
	Description string       `json:"description"`
	Action      PlayerAction `json:"action"`
}

type PublicState struct {
	ID             string                  `json:"id"`
	StateVersion   int                     `json:"stateVersion"`
	Status         MatchStatus             `json:"status"`
	Battlefield    BattlefieldDefinition   `json:"battlefield"`
	PlayerOrder    []string                `json:"playerOrder"`
	Players        []PublicPlayerState     `json:"players"`
	Fighters       map[string]FighterState `json:"fighters"`
	Turn           TurnState               `json:"turn"`
	PendingAttack  *PendingAttack          `json:"pendingAttack,omitempty"`
	WinnerPlayerID string                  `json:"winnerPlayerId,omitempty"`
	EventLog       []Event                 `json:"eventLog"`
}

type PublicPlayerState struct {
	ID            string   `json:"id"`
	HeroID        string   `json:"heroId"`
	HeroFighterID string   `json:"heroFighterId"`
	DeckCount     int      `json:"deckCount"`
	Hand          []string `json:"hand,omitempty"`
	HandCount     int      `json:"handCount"`
	Discard       []string `json:"discard"`
	IsViewer      bool     `json:"isViewer"`
}

func (s MatchState) Clone() MatchState {
	clone := s
	clone.PlayerOrder = append([]string(nil), s.PlayerOrder...)
	clone.Battlefield.Spaces = make(map[string]SpaceDefinition, len(s.Battlefield.Spaces))
	for key, value := range s.Battlefield.Spaces {
		space := value
		space.Zones = append([]string(nil), value.Zones...)
		space.Adjacent = append([]string(nil), value.Adjacent...)
		clone.Battlefield.Spaces[key] = space
	}
	clone.Players = make(map[string]PlayerState, len(s.Players))
	for key, value := range s.Players {
		player := value
		player.Deck = append([]string(nil), value.Deck...)
		player.Hand = append([]string(nil), value.Hand...)
		player.Discard = append([]string(nil), value.Discard...)
		player.FighterIDs = append([]string(nil), value.FighterIDs...)
		clone.Players[key] = player
	}
	clone.Fighters = make(map[string]FighterState, len(s.Fighters))
	for key, value := range s.Fighters {
		clone.Fighters[key] = value
	}
	clone.Turn.StartOfTurnPositions = make(map[string]string, len(s.Turn.StartOfTurnPositions))
	for key, value := range s.Turn.StartOfTurnPositions {
		clone.Turn.StartOfTurnPositions[key] = value
	}
	clone.Turn.AttackBonuses = make(map[string]int, len(s.Turn.AttackBonuses))
	for key, value := range s.Turn.AttackBonuses {
		clone.Turn.AttackBonuses[key] = value
	}
	clone.Turn.CannotLeave = make(map[string]bool, len(s.Turn.CannotLeave))
	for key, value := range s.Turn.CannotLeave {
		clone.Turn.CannotLeave[key] = value
	}
	if s.PendingAttack != nil {
		pending := *s.PendingAttack
		clone.PendingAttack = &pending
	}
	clone.EventLog = make([]Event, 0, len(s.EventLog))
	for _, event := range s.EventLog {
		copyEvent := event
		if event.Payload != nil {
			copyEvent.Payload = make(map[string]any, len(event.Payload))
			for key, value := range event.Payload {
				copyEvent.Payload[key] = value
			}
		}
		clone.EventLog = append(clone.EventLog, copyEvent)
	}
	return clone
}
