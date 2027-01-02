// Package core holds OOT Studio's engine-neutral part: the project model, the undo history and the operation
// registry that the editor's UI and the MCP server both call. Nothing here knows Longshot; what an engine can do is
// behind the Engine interface (engine.go).
package core

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"strings"
)

// Vec3 is a point, a size or a rotation (degrees about x, y, z). World axes are the game's: metres, Y up.
type Vec3 [3]float64

// Project is one mod under development.
type Project struct {
	Format      int          `json:"format"`
	ID          string       `json:"id"` // the mod's id, owner/name
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Description string       `json:"description,omitempty"`
	License     string       `json:"license,omitempty"`
	Engine      string       `json:"engine"` // the engine adapter's name
	Game        string       `json:"game"`   // the game package's id in that engine
	StartScene  string       `json:"startScene,omitempty"`
	Materials   []*Material  `json:"materials"`
	Meshes      []*MeshAsset `json:"meshes"`
	DataPatches []*DataPatch `json:"dataPatches"`
	Songs       []*Song      `json:"songs,omitempty"`
	Quiet       []string     `json:"quietSongs,omitempty"` // the game's own songs that are not known in the project: of GameSongs
	Scripts     []*Script    `json:"scripts,omitempty"`
	Items       []*Item      `json:"items,omitempty"`
	Inventory   Inventory    `json:"inventory"`
	Cutscenes   []*Cutscene  `json:"cutscenes,omitempty"`
	Title       *Title       `json:"title,omitempty"`
	Tracks      []*Track     `json:"tracks,omitempty"`
	UI          *UILook      `json:"ui,omitempty"`
	Events      []*Happening `json:"events,omitempty"`
	Imports     []*Import    `json:"imports,omitempty"`
	Days        *Days        `json:"days,omitempty"`
	World       *WorldMap    `json:"world,omitempty"`
}

// WorldMap is the project's own picture in the place of the game's map of the world. Places are where the names of the
// project's areas stand on it, by their scene, as parts of its width and height from the top left.
type WorldMap struct {
	Picture string                `json:"picture"` // media/...
	OfGame  bool                  `json:"ofGame,omitempty"`
	Places  map[string][2]float64 `json:"places,omitempty"`
	Compass *[2]float64           `json:"compass,omitempty"` // the compass's middle; none: where the game has it
}

// Days is a story of three days: what on the screen tells of them in the project's own areas.
type Days struct {
	Clock  bool     `json:"clock"` // the dial at the foot of the picture
	Cards  bool     `json:"cards"` // a card at each dawn
	Masks  []Mask   `json:"masks,omitempty"`
	People []Person `json:"people,omitempty"`
	// how long a day is, in real minutes; 0: as the game has it. Only a playtest has it: the studio holds the clock back
	Minutes float64 `json:"minutes,omitempty"`
	Sound   string  `json:"sound,omitempty"` // heard as a dawn's card comes up: a file of the project's
	Home    string  `json:"home,omitempty"`  // the scene a song that turns time back takes Link to
	// pictures of the numerals the clock and the cards are written in; none: the game's title face has them
	Numerals *Numerals `json:"numerals,omitempty"`
}

// Numerals are pictures of 0 to 9 and the colon (c), white on clear, in the project's files.
type Numerals struct {
	Dir    string             `json:"dir"`  // media/<name>-, before the numeral
	Wide   map[string]float64 `json:"wide"` // how many times as wide as it is high each is
	OfGame bool               `json:"ofGame,omitempty"`
}

// Mask is a place in the pause menu's page of masks.
type Mask struct {
	Name  string `json:"name"`
	Item  string `json:"item,omitempty"`  // the game's item it is, when it has it
	Says  string `json:"says,omitempty"`  // what it does
	Where string `json:"where,omitempty"` // a hint, until it is found
}

// Person is a row of the notebook.
type Person struct {
	Name  string    `json:"name"`
	Where string    `json:"where"`
	Says  string    `json:"says,omitempty"`
	Meets []Meeting `json:"meets,omitempty"`
}

// Meeting is when someone is to be met, in hours from the first dawn (6 in the morning), up to 72.
type Meeting struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
	What string  `json:"what"`
}

// SkyThing is a model that hangs in an area's sky, drawn by itself over the world: the sun does not light it and it
// throws no shadow.
type SkyThing struct {
	Name   string  `json:"name"`
	File   string  `json:"file"`           // media/....glb
	Ring   string  `json:"ring,omitempty"` // a shell about it that swells from it in waves, its front kept to whoever looks
	At     Vec3    `json:"at"`
	Yaw    float64 `json:"yaw"`
	Pitch  float64 `json:"pitch"`
	Scale  float64 `json:"scale"`
	Every  float64 `json:"every,omitempty"` // seconds between waves, 4 when 0
	Reach  float64 `json:"reach,omitempty"` // how many times its size a wave goes out to, 1.4 when 0
	Color  string  `json:"color,omitempty"` // of the waves
	Shake  float64 `json:"shake,omitempty"` // metres
	Nears  float64 `json:"nears,omitempty"` // how much larger it is each of the three days
	OfGame bool    `json:"ofGame,omitempty"`
}

// Material is a surface made by the studio: a built-in pattern or an image, tinted.
type Material struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Pattern   string  `json:"pattern"` // flat, brick, cobble, planks, grass, dirt, sand, plaster, tiles, metal, image
	Color     string  `json:"color"`   // #rrggbb, multiplied in
	Image     string  `json:"image,omitempty"`
	Roughness float64 `json:"roughness"`
	Metallic  float64 `json:"metallic"`
	TileSize  float64 `json:"tileSize"`          // metres one repeat of the pattern covers
	Texture   string  `json:"texture,omitempty"` // pattern game: the game's own, by its name without _Alb; for playtests
	Over      float64 `json:"over,omitempty"`    // pattern game: Image is painted over it, and it repeats so many times across
}

// MeshAsset is a model of the author's, imported from glTF.
type MeshAsset struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	File      string     `json:"file"`    // project-relative .lsmesh
	Texture   string     `json:"texture"` // project-relative base colour .png
	Source    string     `json:"source"`
	Size      Vec3       `json:"size"`
	Triangles int        `json:"triangles"`
	Colliders []Collider `json:"colliders,omitempty"`
	Normal    string     `json:"normal,omitempty"` // the texture's relief and roughness, when it has them
	Rough     string     `json:"rough,omitempty"`
	Origin    *Origin    `json:"origin,omitempty"`
	OfGame    bool       `json:"ofGame,omitempty"` // made of a game's own: it stays on this PC
}

// Origin says which import of another game's model or place a mesh is of.
type Origin struct {
	Import string `json:"import"`
	Room   int    `json:"room"`
	Key    int    `json:"key"`
	Tex    string `json:"texture,omitempty"`
	Solid  string `json:"solid,omitempty"` // floor or walls: faces that are solid and not seen
	Ground string `json:"ground,omitempty"`
	At     Vec3   `json:"at"` // its own origin in the place
}

// Import is a model or a place read out of the player's own copy of another game, and what was changed of it.
type Import struct {
	ID    string           `json:"id"`
	Name  string           `json:"name"`
	Kind  string           `json:"kind"` // place or model
	Game  string           `json:"game"`
	From  string           `json:"from"` // the place's id, or the model's file and number
	Scale float64          `json:"scale"`
	Glass bool             `json:"glass,omitempty"`
	Crisp bool             `json:"crisp"` // textures not swapped are made larger and sharper
	Swaps map[string]*Swap `json:"swaps"` // by the old texture's key
}

// Swap is what an import wears in place of one of its textures.
type Swap struct {
	Texture string  `json:"texture,omitempty"` // one of the engine's game, by its name without _Alb
	Image   string  `json:"image,omitempty"`   // or a picture of the project's
	Repeat  float64 `json:"repeat"`            // how often it repeats where the old one did once
	Match   float64 `json:"match"`             // 0 to 1: how far it takes on the old one's colour
}

// Collider is a solid box in its object's own space, its position the box's centre.
type Collider struct {
	Position Vec3 `json:"position"`
	Rotation Vec3 `json:"rotation"`
	Size     Vec3 `json:"size"`
}

// DataPatch is a typed change of one of the game's data files (parameters, tables, lighting...).
type DataPatch struct {
	ID          string           `json:"id"`
	Target      string           `json:"target"`
	Description string           `json:"description,omitempty"`
	Kind        string           `json:"kind"` // ops, rows
	Ops         []map[string]any `json:"ops"`
	Enabled     bool             `json:"enabled"`
}

// Scene is an editing space over one of the game's maps: what is added to it and what of it is changed.
type Scene struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Map         string               `json:"map"`             // the map it is: the game's that hosts it, or its zone's own
	Zone        *Zone                `json:"zone,omitempty"`  // set when it is a map of its own, none of the game's
	Chart       *Chart               `json:"chart,omitempty"` // how a zone's map picture is drawn; none: as it comes
	Notes       string               `json:"notes,omitempty"`
	Spawn       Spawn                `json:"spawn"`
	Rooms       []*Room              `json:"rooms"`
	Objects     []*Object            `json:"objects"`
	Overrides   map[string]*Override `json:"overrides"` // changes of the game's own placements, by placement id
	Environment Environment          `json:"environment"`
	Enabled     bool                 `json:"enabled"`         // built into the mod
	Music       *SceneMusic          `json:"music,omitempty"` // what plays in an area of the project's own
	Sky         []*SkyThing          `json:"sky,omitempty"`   // what hangs in its sky
}

// Zone is what a scene that is a map of its own has beside what is in it. Its map holds the scene's things and nothing
// of the game's; its name, in Scene.Map, is made once and kept, since saves and doors name it.
type Zone struct {
	Like  string  `json:"like"`            // the game's map whose sky, light, weather and sounds it takes
	Reach float64 `json:"reach,omitempty"` // metres from the middle to its edges
	Woods string  `json:"woods,omitempty"` // project-relative: the far trees, a line each: x y z kind width height
}

// Spawn is where Link arrives: in a playtest, and by a door that names no other place.
type Spawn struct {
	Set      bool    `json:"set"`
	Position Vec3    `json:"position"`
	Yaw      float64 `json:"yaw"`
}

// Room groups objects.
type Room struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Environment is applied to the running game during playtests, through the engine's own settings.
type Environment struct {
	Hour       *int               `json:"hour,omitempty"`
	FreezeTime bool               `json:"freezeTime,omitempty"`
	Settings   map[string]float64 `json:"settings,omitempty"`
}

// Object kinds.
const (
	KindActor     = "actor"     // one of the game's actors, placed
	KindShape     = "shape"     // a built-in solid with a material
	KindMesh      = "mesh"      // an imported model
	KindCollision = "collision" // an invisible solid box
	KindWarp      = "warp"      // a volume that takes Link to another scene
	KindTerrain   = "terrain"   // sculpted ground
	KindTrigger   = "trigger"   // a volume an event of the project waits for Link in
	KindArrival   = "arrival"   // a named place of a zone where a door can lead
)

// Object is one thing in a scene. Its origin is the centre of its base (an actor's, its feet).
type Object struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Room     string `json:"room,omitempty"`
	Position Vec3   `json:"position"`
	Rotation Vec3   `json:"rotation"`
	Scale    Vec3   `json:"scale"`
	Hidden   bool   `json:"hidden,omitempty"` // in the editor only
	Locked   bool   `json:"locked,omitempty"`

	Actor       string         `json:"actor,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
	Layer       string         `json:"layer,omitempty"` // dynamic or static
	CreateRange float64        `json:"createRange,omitempty"`

	Shape     string     `json:"shape,omitempty"` // box, plane, wedge, stairs, cylinder, cone, sphere
	Size      Vec3       `json:"size,omitempty"`
	Material  string     `json:"material,omitempty"`
	Mesh      string     `json:"mesh,omitempty"`
	Collision string     `json:"collision,omitempty"` // auto, box, custom, none
	Physics   string     `json:"physics,omitempty"`
	Colliders []Collider `json:"colliders,omitempty"`

	Warp *Warp `json:"warp,omitempty"`

	Terrain *Terrain `json:"terrain,omitempty"`
}

// Terrain is sculpted ground. Its shape and paint are in a file named by its content, never changed once written, so
// that every step of the undo history has its own.
type Terrain struct {
	File   string         `json:"file"` // project-relative
	Cells  [2]int         `json:"cells"`
	Cell   float64        `json:"cell"` // metres
	Low    float64        `json:"low"`  // its lowest and highest height, from its position
	High   float64        `json:"high"`
	Layers []TerrainLayer `json:"layers"`
	Detail int            `json:"detail"`          // texels a side of each chunk's texture
	Solid  string         `json:"solid"`           // mesh, solids, boxes or none
	Drawn  string         `json:"drawn,omitempty"` // studio: as the studio paints it, not as the game's own ground
	Check  *TerrainCheck  `json:"check,omitempty"`
}

// Far says whether it is land to look at alone, which Link does not come to: what lies round an area.
func (t *Terrain) Far() bool { return t.Solid == "none" }

// TerrainLayer is a ground painted on: a material of the project's, or a texture of the game's.
type TerrainLayer struct {
	Name     string  `json:"name"`
	Material string  `json:"material,omitempty"`
	Texture  string  `json:"texture,omitempty"` // the game's, by its name without _Alb
	Tile     float64 `json:"tile"`              // metres a repeat
	Physics  string  `json:"physics"`
	Grass    string  `json:"grass,omitempty"`       // the game's grass that grows on it, one of terrain.Grasses
	Length   float64 `json:"grassLength,omitempty"` // metres, 0.28 when 0
	Dense    float64 `json:"grassDense,omitempty"`  // 0 to 1, 1 when 0
	Plants   string  `json:"plants,omitempty"`      // the game's small plants among it, one of terrain.Plantings
	Lush     float64 `json:"plantsDense,omitempty"` // 0 to 1, 0.5 when 0
	Stones   string  `json:"stones,omitempty"`      // the game's small stones on it, one of terrain.Pebbles
	Rocky    float64 `json:"stonesDense,omitempty"` // 0 to 1, 0.3 when 0
}

// TerrainCheck is what the running game said of a terrain: Link set down on many of its points.
type TerrainCheck struct {
	At      string  `json:"at"`
	File    string  `json:"file"` // the shape that was checked
	Solid   string  `json:"solid"`
	Points  int     `json:"points"`
	Landed  int     `json:"landed"`
	Worst   float64 `json:"worst"` // metres between where he stood and the ground drawn
	Mean    float64 `json:"mean"`
	OK      bool    `json:"ok"`
	Rays    int     `json:"rays,omitempty"`    // rays cast down on it all over
	Stopped int     `json:"stopped,omitempty"` // of them, those it stopped
	Taken   []Vec3  `json:"taken,omitempty"`   // where the host map took Link away (out of its bounds)
}

// Warp is where a warp volume leads: a scene, or a map of the game's.
type Warp struct {
	Scene   string `json:"scene,omitempty"`
	Map     string `json:"map,omitempty"`
	Arrival string `json:"arrival,omitempty"` // an arrival object of that scene, or a start place of that map; none: its own
}

// Override changes one of the game's own placements.
type Override struct {
	Actor    string         `json:"actor"` // what the game places there, for the record
	Layer    string         `json:"layer"`
	Removed  bool           `json:"removed,omitempty"`
	Replace  string         `json:"replace,omitempty"`
	Position *Vec3          `json:"position,omitempty"`
	Rotation *Vec3          `json:"rotation,omitempty"`
	Scale    *Vec3          `json:"scale,omitempty"`
	Params   map[string]any `json:"params,omitempty"`
}

// Error is a refusal with a code an agent can act on.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
	Details any    `json:"details,omitempty"`
}

func (e *Error) Error() string {
	if e.Hint != "" {
		return e.Message + " (" + e.Hint + ")"
	}
	return e.Message
}

// Errf makes an Error.
func Errf(code, format string, a ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...)}
}

// WithHint adds what to do about it.
func (e *Error) WithHint(h string) *Error { e.Hint = h; return e }

// NewID makes a short unique id.
func NewID(prefix string) string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// Slug is a name as an id.
func Slug(s string) string {
	s = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		s = "untitled"
	}
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	return s
}

func finite(v Vec3) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) > 1e6 {
			return false
		}
	}
	return true
}

// ShapeNames are the built-in solids.
var ShapeNames = []string{"box", "plane", "wedge", "stairs", "cylinder", "cone", "sphere"}

// PatternNames are the built-in material patterns.
var PatternNames = []string{"flat", "brick", "cobble", "planks", "grass", "dirt", "sand", "plaster", "tiles", "metal", "image", "game"}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Object finds an object by id.
func (s *Scene) Object(id string) *Object {
	for _, o := range s.Objects {
		if o.ID == id {
			return o
		}
	}
	return nil
}

// Room finds a room by id.
func (s *Scene) Room(id string) *Room {
	for _, r := range s.Rooms {
		if r.ID == id {
			return r
		}
	}
	return nil
}

// Material finds a material by id.
func (p *Project) Material(id string) *Material {
	for _, m := range p.Materials {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// Mesh finds an imported model by id.
func (p *Project) Mesh(id string) *MeshAsset {
	for _, m := range p.Meshes {
		if m.ID == id {
			return m
		}
	}
	return nil
}
