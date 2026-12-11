package websocket

// Game rules: starting a game, rolling dice, landing on tiles, prison, debt,
// bankruptcy and the end of the game. Properties (buying, rent, houses) are in
// property.go.
//
// All game data lives in Pool.GameState. A Client is only a connection: to
// change a player's money or position, look the player up with pool.player().

import (
	"fmt"
	"math/rand"
)

type Player struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Money             int    `json:"money"`
	Position          int    `json:"position"`
	InJail            bool   `json:"in_jail"`
	RoundsInJail      int    `json:"rounds_in_jail"`
	IsBankrupt        bool   `json:"is_bankrupt"`
	GetOutOfJailCards int    `json:"get_out_of_jail_cards"`
}

type GameSettings struct {
	StartingMoney  int  `json:"startMoney"` // key name used by the frontend
	BoardSize      int  `json:"boardSize"`  // not used: there is only the board with 40 tiles
	RoundMoney     int  `json:"roundMoney"`
	VacationCash   bool `json:"vacationCash"`
	Auction        bool `json:"auction"`
	NoRentInPrison bool `json:"noRentInPrison"`
	EvenBuildings  bool `json:"evenBuildings"`
}

// withDefaults fills in the settings the frontend left out (0 means "not set").
func withDefaults(s GameSettings) GameSettings {
	if s.StartingMoney <= 0 {
		s.StartingMoney = 1500
	}
	if s.RoundMoney <= 0 {
		s.RoundMoney = 200
	}
	return s
}

// GameState is the single source of truth for a running game.
type GameState struct {
	Players     []*Player `json:"players"` // in turn order
	CurrentTurn int       `json:"currentTurn"`
	Phase       string    `json:"phase"`
	Tiles       []tile    `json:"tiles"`       // this room's own board
	Trade       *Trade    `json:"trade"`       // open player deal, or null
	Started     bool      `json:"started"`     // true while a game is running
	LastDice    int       `json:"lastDice"`    // total of the last roll (for utility rent)
	VacationPot int       `json:"vacationPot"` // money waiting on "Ferien" (vacationCash setting)
}

type GameResults struct {
	Winner Player `json:"winner"`
}

func NewGameState() GameState {
	return GameState{
		Players:     []*Player{},
		CurrentTurn: 0,
		Tiles:       newTiles(),
	}
}

// ---------------------------------------------------------------------------
// Looking up players
// ---------------------------------------------------------------------------

// player returns the player with this ID, or nil if they are not in the game.
func (pool *Pool) player(id string) *Player {
	for _, p := range pool.GameState.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// playerOf returns the client's player, or sends an error and returns nil
// if the client is not part of the game.
func (pool *Pool) playerOf(client *Client) *Player {
	p := pool.player(client.ID)
	if p == nil {
		client.send(Message{Type: MsgError, Body: "Du spielst in diesem Spiel nicht mit"})
	}
	return p
}

// tileOf returns the tile the player is standing on. It is a pointer into this
// room's board, so changes (like setting OwnerID) are saved.
func (pool *Pool) tileOf(player *Player) *tile {
	return &pool.GameState.Tiles[player.Position]
}

func (pool *Pool) currentPlayer() *Player {
	return pool.GameState.Players[pool.GameState.CurrentTurn]
}

// clientOf returns the connection of the player with this ID, or nil if they are offline.
func (pool *Pool) clientOf(playerID string) *Client {
	for c := range pool.Clients {
		if c.ID == playerID {
			return c
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Starting
// ---------------------------------------------------------------------------

func (pool *Pool) CreateGame(client *Client) {
	if client.ID != pool.OwnerID {
		client.send(Message{Type: MsgError, Body: "Nur der Besitzer kann ein neues Spiel erstellen"})
		return
	}
	if len(pool.Clients) < 2 {
		client.send(Message{Type: MsgError, Body: "Es müssen mindestens 2 Spieler im Spiel sein"})
		return
	}
	if pool.GameState.Started {
		client.send(Message{Type: MsgError, Body: "Das Spiel läuft bereits"})
		return
	}
	settings := pool.GameSettings
	pool.GameState = NewGameState() // also gives a fresh board with nothing owned
	pool.GameState.Started = true
	pool.GameState.Phase = PhaseRoll
	pool.GameResults = GameResults{} // forget the winner of the last game

	for client := range pool.Clients {
		pool.GameState.Players = append(pool.GameState.Players, &Player{
			ID:    client.ID,
			Name:  client.Name,
			Money: settings.StartingMoney,
		})
	}

	updateMsg := Message{
		Type: MsgChat,
		Body: fmt.Sprintf("Game created with settings: %+v", settings),
	}

	pool.sendAll(updateMsg)
}

// ---------------------------------------------------------------------------
// Turn
// ---------------------------------------------------------------------------

// What the game is waiting for (GameState.Phase).
//
//	roll    -> the current player may roll (and pay for prison, use a jail card, buy houses)
//	decide  -> they landed on a free property: BUY_PROPERTY or DECLINE
//	auction -> the property is being auctioned; the turn ends when it's over
//	debt    -> the current player has negative money: SELL_PROPERTY, trade or DECLARE_BANKRUPTCY
//	over    -> the game has ended (see GameEnd)
const (
	PhaseRoll    = "roll"
	PhaseDecide  = "decide"
	PhaseAuction = "auction"
	PhaseDebt    = "debt"
	PhaseOver    = "over"
)

// requireTurn returns the client's player if it's their turn and the game is in
// the given phase. Otherwise it sends an error and returns nil.
func (pool *Pool) requireTurn(client *Client, phase string) *Player {
	if len(pool.GameState.Players) == 0 {
		client.send(Message{Type: MsgError, Body: "Das Spiel hat noch nicht begonnen"})
		return nil
	}
	player := pool.playerOf(client)
	if player == nil {
		return nil
	}
	if player != pool.currentPlayer() {
		client.send(Message{Type: MsgError, Body: "Du bist nicht dran!"})
		return nil
	}
	if pool.GameState.Phase != phase {
		client.send(Message{Type: MsgError, Body: "Das geht gerade nicht"})
		return nil
	}
	return player
}

func (pool *Pool) HandleRollDice(client *Client) {
	player := pool.requireTurn(client, PhaseRoll)
	if player == nil {
		return
	}

	oldPosition := player.Position

	dice1 := rand.Intn(6) + 1
	dice2 := rand.Intn(6) + 1
	totalStep := dice1 + dice2
	pool.GameState.LastDice = totalStep

	//Make sure Player is still in jail and handle all that :)
	if player.InJail {
		if dice1 == dice2 {
			// Doubles: free, but they stay on the prison tile this turn.
			player.InJail = false
			player.RoundsInJail = 0
		} else {
			player.RoundsInJail++
			// After 3 failed rolls they have to pay and are free.
			if player.RoundsInJail >= 3 {
				pool.payBank(player, prisonFee)
				player.InJail = false
				player.RoundsInJail = 0
				pool.HandlePlayerDebt(player)
			}
			if pool.GameState.Phase != PhaseDebt {
				pool.nextTurn()
			}
			return
		}
	} else {
		player.Position = (player.Position + totalStep) % len(pool.GameState.Tiles)
	}

	// Give Player their money if they pass the start field (double for landing on it).
	if player.Position == 0 {
		player.Money += pool.GameSettings.RoundMoney * 2
	} else if player.Position < oldPosition {
		player.Money += pool.GameSettings.RoundMoney
	}

	pool.HandlePlayerLanding(player)
	pool.HandlePlayerDebt(player)

	rollData := DiceRollData{
		PlayerName: player.Name,
		Dice1:      dice1,
		Dice2:      dice2,
		Total:      totalStep,
		Position:   player.Position,
		Money:      player.Money,
	}

	updateMsg := Message{
		Type: MsgGameEvent,
		Body: rollData,
	}

	// End the turn, unless the player still has to decide whether to buy or is in debt.
	if pool.GameState.Phase != PhaseDecide && pool.GameState.Phase != PhaseDebt {
		pool.nextTurn()
	}

	// sendAll, not pool.Broadcast: we are already inside the room loop, and
	// sending to Broadcast here would wait forever for ourselves.
	pool.sendAll(updateMsg)
}

// nextTurn passes the turn to the next player, who starts by rolling.
// Every turn ends with exactly one call to it. Bankrupt and offline players
// are skipped.
func (pool *Pool) nextTurn() {
	// The game is over: there is no next turn.
	if pool.GameState.Phase == PhaseOver {
		return
	}

	players := pool.GameState.Players
	for i := 0; i < len(players); i++ {
		pool.GameState.CurrentTurn = (pool.GameState.CurrentTurn + 1) % len(players)
		next := pool.currentPlayer()
		if !next.IsBankrupt && pool.clientOf(next.ID) != nil {
			break
		}
	}
	pool.GameState.Phase = PhaseRoll
	pool.GameState.Trade = nil // an open offer ends with the turn
}

// HandlePlayerLanding applies the effect of the tile the player is standing on.
func (pool *Pool) HandlePlayerLanding(player *Player) {
	t := pool.tileOf(player)

	switch t.Type {
	case "tax":
		pool.payBank(player, t.Price)
	case "goToJail":
		player.Position = 10
		player.InJail = true
		player.RoundsInJail = 0
	case "vacation":
		// The player gets everything that was paid to the bank (vacationCash setting).
		player.Money += pool.GameState.VacationPot
		pool.GameState.VacationPot = 0
	case "property", "airport", "utility":
		pool.handleProperty(player, t)
	case "chance":
		pool.useCard(player, drawCard(chanceCards))
	case "community":
		pool.useCard(player, drawCard(communityCards))
	}
}

// payBank takes money from the player for the bank: taxes, fees and cards.
// With the vacationCash setting, the money goes into the pot on "Ferien".
func (pool *Pool) payBank(player *Player, amount int) {
	player.Money -= amount
	if pool.GameSettings.VacationCash {
		pool.GameState.VacationPot += amount
	}
}

// useCard shows everyone the card and then does what it says.
func (pool *Pool) useCard(player *Player, card Card) {
	pool.sendAll(Message{Type: MsgCard, Body: card})

	oldPosition := player.Position
	pool.executeCard(card, player)

	// If the card moved the player (but not to prison), handle the new tile too:
	// buying, rent, tax or another card.
	if player.Position == oldPosition || player.InJail {
		return
	}

	// Two cards change the rent on someone else's airport or utility.
	t := pool.tileOf(player)
	if t.OwnerID != "" && t.OwnerID != player.ID {
		switch card.Type {
		case "nearestAirportDouble":
			pool.payRent(player, t, pool.rentFor(t)*2)
			return
		case "nearestUtility":
			pool.payRent(player, t, pool.GameState.LastDice*10)
			return
		}
	}

	pool.HandlePlayerLanding(player)
}

// ---------------------------------------------------------------------------
// Prison
// ---------------------------------------------------------------------------

// What it costs to get out of prison.
const prisonFee = 150

// PayForPrison is only allowed on your own turn, before rolling.
func (pool *Pool) PayForPrison(client *Client) {
	player := pool.requireTurn(client, PhaseRoll)
	if player == nil {
		return
	}
	if !player.InJail {
		client.send(Message{Type: MsgError, Body: "Du bist nicht im Gefängnis"})
		return
	}
	if player.Money < prisonFee {
		// They can still try to roll doubles instead.
		client.send(Message{Type: MsgError, Body: "Nicht genug Geld"})
		return
	}
	pool.payBank(player, prisonFee)
	player.InJail = false
	player.RoundsInJail = 0
}

// ---------------------------------------------------------------------------
// Debt
// ---------------------------------------------------------------------------

// HandlePlayerDebt puts the game in "debt" if the player has negative money.
// The turn then waits until they sell enough or give up.
func (pool *Pool) HandlePlayerDebt(player *Player) {
	if player.Money < 0 {
		pool.GameState.Phase = PhaseDebt
		pool.sendAll(Message{Type: MsgDebt, Body: player.Name})
	}
}

// checkDebtPaid ends the turn once the player in debt has money again.
func (pool *Pool) checkDebtPaid() {
	if pool.GameState.Phase == PhaseDebt && pool.currentPlayer().Money >= 0 {
		pool.nextTurn()
	}
}

// ---------------------------------------------------------------------------
// Bankruptcy
// ---------------------------------------------------------------------------

// declareBankruptcy takes the player out of the game. They stay in the player
// list (so CurrentTurn still points to the right player) and can keep watching.
func (pool *Pool) declareBankruptcy(player *Player) {
	player.IsBankrupt = true
	player.Money = 0

	// Free their properties and remove the houses.
	for i := range pool.GameState.Tiles {
		t := &pool.GameState.Tiles[i]
		if t.OwnerID == player.ID {
			t.OwnerID = ""
			t.Houses = 0
		}
	}

	pool.GameEnd()
}

// handleBankruptcy: the player in debt gives up.
func (pool *Pool) handleBankruptcy(client *Client) {
	player := pool.requireTurn(client, PhaseDebt)
	if player == nil {
		return
	}
	pool.declareBankruptcy(player)
	pool.nextTurn() // does nothing if the game is over
}

// ---------------------------------------------------------------------------
// GameEnd
// ---------------------------------------------------------------------------

// GameEnd ends the game if only one player is not bankrupt. That player wins.
// Call it every time a player goes bankrupt.
func (pool *Pool) GameEnd() {
	playersLeft := 0
	var winner *Player
	for _, p := range pool.GameState.Players {
		if !p.IsBankrupt {
			playersLeft++
			winner = p
		}
	}
	if playersLeft != 1 {
		return
	}

	pool.GameResults.Winner = *winner
	pool.GameState.Phase = PhaseOver // no action needs this phase, so nothing works anymore
	pool.GameState.Trade = nil
	pool.GameState.Started = false

	pool.sendAll(Message{Type: MsgGameOver, Body: pool.GameResults})
}
