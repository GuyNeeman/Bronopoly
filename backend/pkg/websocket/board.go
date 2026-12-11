package websocket

// The board: what a tile is, and the 40 tiles.

type tile struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`                 // "start", "property", "airport", "utility", "tax", "chance", "community", "jail", "vacation", "goToJail"
	Country    string `json:"country,omitempty"`    // only for properties
	Price      int    `json:"price,omitempty"`      // what it costs to buy; for a tax tile, the tax
	Rent       int    `json:"rent,omitempty"`       // rent without houses (only for properties)
	HousePrice int    `json:"housePrice,omitempty"` // what one house costs (only for properties)
	OwnerID    string `json:"ownerId,omitempty"`    // "" = nobody owns it
	Houses     int    `json:"houses,omitempty"`     // 0-4 houses, 5 = hotel
}

// newTiles returns a fresh copy of the board for one room, so ownership in one
// room doesn't leak into others.
func newTiles() []tile {
	return append([]tile(nil), defaultTiles...)
}

// defaultTiles is the board, in order.
// Fields: ID, Name, Type, Country, Price, Rent, HousePrice, OwnerID, Houses.
// Never change it directly; each room works on its own copy (GameState.Tiles).
var defaultTiles = []tile{
	{0, "Start", "start", "", 0, 0, 0, "", 0},
	{1, "Athen", "property", "Griechenland", 60, 2, 50, "", 0},
	{2, "Gemeinschaftskarte", "community", "", 0, 0, 0, "", 0},
	{3, "Thessaloniki", "property", "Griechenland", 60, 4, 50, "", 0},
	{4, "Einkommenssteuer", "tax", "", 200, 0, 0, "", 0},
	{5, "Flughafen Zürich", "airport", "", 200, 0, 0, "", 0},
	{6, "Rom", "property", "Italien", 100, 6, 50, "", 0},
	{7, "Ereigniskarte", "chance", "", 0, 0, 0, "", 0},
	{8, "Mailand", "property", "Italien", 100, 6, 50, "", 0},
	{9, "Venedig", "property", "Italien", 120, 8, 50, "", 0},

	{10, "Gefängnis", "jail", "", 0, 0, 0, "", 0},
	{11, "Madrid", "property", "Spanien", 140, 10, 100, "", 0},
	{12, "Elektrizitätswerk", "utility", "", 150, 0, 0, "", 0},
	{13, "Barcelona", "property", "Spanien", 140, 10, 100, "", 0},
	{14, "Sevilla", "property", "Spanien", 160, 12, 100, "", 0},
	{15, "Flughafen Frankfurt", "airport", "", 200, 0, 0, "", 0},
	{16, "Berlin", "property", "Deutschland", 180, 14, 100, "", 0},
	{17, "Gemeinschaftskarte", "community", "", 0, 0, 0, "", 0},
	{18, "München", "property", "Deutschland", 180, 14, 100, "", 0},
	{19, "Hamburg", "property", "Deutschland", 200, 16, 100, "", 0},

	{20, "Ferien", "vacation", "", 0, 0, 0, "", 0},
	{21, "Paris", "property", "Frankreich", 220, 18, 150, "", 0},
	{22, "Ereigniskarte", "chance", "", 0, 0, 0, "", 0},
	{23, "Lyon", "property", "Frankreich", 220, 18, 150, "", 0},
	{24, "Marseille", "property", "Frankreich", 240, 20, 150, "", 0},
	{25, "Flughafen Paris", "airport", "", 200, 0, 0, "", 0},
	{26, "London", "property", "Grossbritannien", 260, 22, 150, "", 0},
	{27, "Manchester", "property", "Grossbritannien", 260, 22, 150, "", 0},
	{28, "Wasserwerk", "utility", "", 150, 0, 0, "", 0},
	{29, "Liverpool", "property", "Grossbritannien", 280, 24, 150, "", 0},

	{30, "Geh ins Gefängnis", "goToJail", "", 0, 0, 0, "", 0},
	{31, "Tokio", "property", "Japan", 300, 26, 200, "", 0},
	{32, "Osaka", "property", "Japan", 300, 26, 200, "", 0},
	{33, "Gemeinschaftskarte", "community", "", 0, 0, 0, "", 0},
	{34, "Kyoto", "property", "Japan", 320, 28, 200, "", 0},
	{35, "Flughafen New York", "airport", "", 200, 0, 0, "", 0},
	{36, "Ereigniskarte", "chance", "", 0, 0, 0, "", 0},
	{37, "Zürich", "property", "Schweiz", 350, 35, 200, "", 0},
	{38, "Luxussteuer", "tax", "", 100, 0, 0, "", 0},
	{39, "Genf", "property", "Schweiz", 400, 50, 200, "", 0},
}
