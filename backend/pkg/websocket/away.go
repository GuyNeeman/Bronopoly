package websocket

// When the player whose turn it is leaves (closes the tab), the game waits a
// little, because they may only be reloading the page. If they are not back in
// time, their turn is skipped. Offline players are also skipped by nextTurn.
//
// Like the auction timer, everything here runs inside the room loop (Start).

import "time"

const awayTime = 30 * time.Second

// playerLeft is called by the room loop when a client has left the room.
func (pool *Pool) playerLeft(client *Client) {
	// No game, or the player is still here in another tab.
	if !pool.GameState.Started || pool.clientOf(client.ID) != nil {
		return
	}

	// An open trade with them can't be answered anymore.
	trade := pool.GameState.Trade
	if trade != nil && (trade.FromID == client.ID || trade.ToID == client.ID) {
		pool.GameState.Trade = nil
	}

	// It's their turn: give them some time to come back.
	if pool.currentPlayer().ID == client.ID {
		pool.awayTimer = time.NewTimer(awayTime)
	}
}

// awayTimeout fires when the current player has been gone for too long.
// With no timer it returns nil, which a select never receives from.
func (pool *Pool) awayTimeout() <-chan time.Time {
	if pool.awayTimer == nil {
		return nil
	}
	return pool.awayTimer.C
}

// playerAway runs when the away timer is over.
func (pool *Pool) playerAway() {
	pool.awayTimer = nil
	if !pool.GameState.Started {
		return
	}

	player := pool.currentPlayer()
	if pool.clientOf(player.ID) != nil {
		return // they came back in time
	}

	switch pool.GameState.Phase {
	case PhaseRoll, PhaseDecide:
		pool.nextTurn()
	case PhaseDebt:
		// Nobody is there to pay the debt.
		pool.declareBankruptcy(player)
		pool.nextTurn()
	}
	// In an auction nothing needs to happen: it ends by itself and then
	// nextTurn skips the offline player.
}
