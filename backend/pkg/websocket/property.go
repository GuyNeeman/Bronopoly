package websocket

// Properties: buying, rent, houses and selling to the bank.
// "Property" here means every tile you can own: streets, airports and utilities.

// ---------------------------------------------------------------------------
// Landing on a property
// ---------------------------------------------------------------------------

func (pool *Pool) handleProperty(player *Player, t *tile) {
	if t.OwnerID == "" {
		//Ask Player if they want to buy the property
		// If they're offline nobody can answer, so the turn just goes on.
		if c := pool.clientOf(player.ID); c != nil {
			c.send(Message{Type: MsgBuyProperty, Body: t.Name})
			pool.GameState.Phase = PhaseDecide
		}
		return
	}
	// No rent on your own property.
	if t.OwnerID == player.ID {
		return
	}
	pool.payRent(player, t, pool.rentFor(t))
}

// handleBuy is the answer "yes" to MsgBuyProperty.
func (pool *Pool) handleBuy(client *Client) {
	player := pool.requireTurn(client, PhaseDecide)
	if player == nil {
		return
	}
	if !pool.buyProperty(player, pool.tileOf(player)) {
		// Stay in "decide": the player can still DECLINE.
		client.send(Message{Type: MsgError, Body: "Nicht genug Geld"})
		return
	}
	pool.nextTurn()
}

// handleDecline is the answer "no" to MsgBuyProperty.
func (pool *Pool) handleDecline(client *Client) {
	player := pool.requireTurn(client, PhaseDecide)
	if player == nil {
		return
	}
	if pool.GameSettings.Auction {
		pool.startAuction(pool.tileOf(player)) // endAuction ends the turn
		return
	}
	pool.nextTurn()
}

// buyProperty buys t for the player. Returns false if they can't afford it.
func (pool *Pool) buyProperty(player *Player, t *tile) bool {
	if player.Money < t.Price {
		return false
	}
	player.Money -= t.Price
	t.OwnerID = player.ID
	return true
}

// ---------------------------------------------------------------------------
// Rent
// ---------------------------------------------------------------------------

// Rent on a street goes up with every house: rent × factor. 5 houses = hotel.
// These are about the factors of the original game. In simulated games
// (3-4 players, start money 1500-2000) a game takes about 220-300 turns,
// which is 1.5-2 hours.
var houseRentFactor = []float64{1, 5, 15, 40, 55, 70}

// Rent on an airport depends on how many airports the owner has (1 to 4).
var airportRent = []int{0, 25, 50, 100, 200}

// rentFor returns the rent for landing on someone else's tile.
func (pool *Pool) rentFor(t *tile) int {
	switch t.Type {
	case "airport":
		return airportRent[pool.countOwned(t.OwnerID, "airport")]
	case "utility":
		// 4 × the dice, or 10 × the dice if the owner has both utilities.
		if pool.countOwned(t.OwnerID, "utility") == 2 {
			return pool.GameState.LastDice * 10
		}
		return pool.GameState.LastDice * 4
	default:
		rent := int(float64(t.Rent) * houseRentFactor[t.Houses])
		// Without houses, the rent is double if the owner has the whole country.
		if t.Houses == 0 && pool.ownsCountry(pool.player(t.OwnerID), t.Country) {
			rent *= 2
		}
		return rent
	}
}

// payRent moves the rent from the player to the owner of t.
func (pool *Pool) payRent(player *Player, t *tile, rent int) {
	owner := pool.player(t.OwnerID)

	// With this setting, an owner in prison gets no rent.
	if pool.GameSettings.NoRentInPrison && owner.InJail {
		return
	}

	player.Money -= rent
	owner.Money += rent
}

// countOwned counts how many tiles of this type the player owns.
func (pool *Pool) countOwned(playerID string, tileType string) int {
	count := 0
	for _, t := range pool.GameState.Tiles {
		if t.Type == tileType && t.OwnerID == playerID {
			count++
		}
	}
	return count
}

// ---------------------------------------------------------------------------
// Houses
// ---------------------------------------------------------------------------

// handleBuyHouse builds one house on a street, on your own turn before rolling.
// You need every street of that country first. The 5th house is a hotel.
func (pool *Pool) handleBuyHouse(client *Client, tileNumber int) {
	player := pool.requireTurn(client, PhaseRoll)
	if player == nil {
		return
	}
	if !pool.ownsAll(player, []int{tileNumber}) {
		client.send(Message{Type: MsgError, Body: "Das gehört dir nicht"})
		return
	}

	t := &pool.GameState.Tiles[tileNumber]
	if t.Type != "property" {
		client.send(Message{Type: MsgError, Body: "Hier kann man nicht bauen"})
		return
	}
	if !pool.ownsCountry(player, t.Country) {
		client.send(Message{Type: MsgError, Body: "Dir gehört noch nicht ganz " + t.Country})
		return
	}
	if t.Houses >= 5 {
		client.send(Message{Type: MsgError, Body: "Hier steht schon ein Hotel"})
		return
	}
	// With this setting, you build evenly: first one house everywhere, then two, ...
	if pool.GameSettings.EvenBuildings && !pool.hasFewestHouses(t) {
		client.send(Message{Type: MsgError, Body: "Baue zuerst auf den anderen Feldern von " + t.Country})
		return
	}
	if player.Money < t.HousePrice {
		client.send(Message{Type: MsgError, Body: "Nicht genug Geld"})
		return
	}

	player.Money -= t.HousePrice
	t.Houses++
}

// ownsCountry returns true if the player owns every street of this country.
func (pool *Pool) ownsCountry(player *Player, country string) bool {
	for _, t := range pool.GameState.Tiles {
		if t.Country == country && t.OwnerID != player.ID {
			return false
		}
	}
	return true
}

// hasFewestHouses returns true if no other street of t's country has fewer houses than t.
func (pool *Pool) hasFewestHouses(t *tile) bool {
	for _, other := range pool.GameState.Tiles {
		if other.Country == t.Country && other.Houses < t.Houses {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Selling to the bank
// ---------------------------------------------------------------------------

// handleSellProperty sells a tile back to the bank, only to pay off debt.
// The player gets half the price, and half the price of every house on it.
func (pool *Pool) handleSellProperty(client *Client, tileNumber int) {
	player := pool.requireTurn(client, PhaseDebt)
	if player == nil {
		return
	}
	if !pool.ownsAll(player, []int{tileNumber}) {
		client.send(Message{Type: MsgError, Body: "Das gehört dir nicht"})
		return
	}

	t := &pool.GameState.Tiles[tileNumber]
	player.Money += t.Price/2 + t.Houses*t.HousePrice/2
	t.OwnerID = ""
	t.Houses = 0

	pool.checkDebtPaid()
}
