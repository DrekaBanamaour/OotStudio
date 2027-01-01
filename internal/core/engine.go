package core

import (
	"context"
	"time"
)

// Engine is what an engine adapter gives the studio. Longshot's is internal/longshot; another game's package on the
// same engine is the same adapter with another Capabilities, and another engine a new implementation.
type Engine interface {
	Name() string
	// Status says where the engine is, whether it is usable and what is running.
	Status() EngineStatus
	// Capabilities are the game's own facts the editor must not assume.
	Capabilities() Capabilities

	Maps(ctx context.Context) ([]MapInfo, error)
	// Map gives a map's own placements, exporting it first when it has not been.
	Map(ctx context.Context, name string, progress func(string)) (*MapData, error)
	// MapIfReady gives a map's placements only when they are already exported.
	MapIfReady(name string) *MapData
	// Arrivals are the places of a map a door can lead to, by name.
	Arrivals(ctx context.Context, name string) ([]Arrival, error)
	SearchAssets(ctx context.Context, q AssetQuery) (*AssetPage, error)
	// Models makes the previews (models and textures) of these actors.
	Models(ctx context.Context, actors []string, progress func(string)) (map[string]ModelInfo, error)

	// Textures gives the files of some of the game's textures, by name, reading them out of the game when need be.
	Textures(ctx context.Context, names []string, progress func(string)) (map[string]string, error)

	// Events are the names of the game's own events.
	Events(ctx context.Context) ([]string, error)
	// EventRead is one of them written out.
	EventRead(ctx context.Context, name string) (any, error)
	DataFiles(ctx context.Context, prefix, contains string, limit int) ([]string, int, error)
	DataRead(ctx context.Context, path string) (any, error)

	ImportMesh(ctx context.Context, src, outMesh, outImage string, scale, height, yaw float64) (*MeshAsset, error)
	// Build compiles the project into something the engine loads; release leaves the studio's own live link out.
	Build(ctx context.Context, p *Project, scenes []*Scene, dir string, release bool) (*BuildReport, error)
	Package(ctx context.Context, p *Project, scenes []*Scene, dir, out string) (*BuildReport, error)

	PlayStart(ctx context.Context, p *Project, scenes []*Scene, dir, scene string, opt PlayOptions) error
	PlayStop(ctx context.Context) error
	// ForgetSave lets go of what was saved in a project's playtests.
	ForgetSave(projectID string) error
	Live() LiveLink
	// APISearch looks things up in what the engine lets scripts do.
	APISearch(ctx context.Context, query string, limit int) (any, error)
}

// LiveLink talks to the running game.
type LiveLink interface {
	Connected() bool
	Status(ctx context.Context) (map[string]any, error)
	Call(ctx context.Context, fn string, args any) (any, error)
	// Run runs a piece of script code in the game and gives its value.
	Run(ctx context.Context, code string, wait time.Duration) (any, error)
	Request(ctx context.Context, cmd string, args map[string]any) (map[string]any, error)
	Screenshot(ctx context.Context) ([]byte, error)
	Log(n int) []string
}

// PlayOptions are a playtest's.
type PlayOptions struct {
	Windowed   bool `json:"windowed"`
	Title      bool `json:"title"`      // stops at the title screen
	FullAccess bool `json:"fullAccess"` // for code run in it later: every permission a project may have that is of use there
}

// EngineStatus is an adapter's state.
type EngineStatus struct {
	Ready    bool           `json:"ready"`
	Problem  string         `json:"problem,omitempty"`
	Version  string         `json:"version,omitempty"`
	Playing  bool           `json:"playing"`
	Live     bool           `json:"live"`
	Phase    string         `json:"phase,omitempty"`
	Paths    map[string]any `json:"paths,omitempty"`
	LastExit string         `json:"lastExit,omitempty"`
}

// Capabilities are a game's facts.
type Capabilities struct {
	Game             string   `json:"game"`
	GameName         string   `json:"gameName"`
	PhysicsMaterials []string `json:"physicsMaterials"`
	CollisionShapes  []string `json:"collisionShapes"`
	MapVariants      []string `json:"mapVariants"` // suffixes of a map's name that are versions of it
	NewMaps          bool     `json:"newMaps"`     // whether the engine loads maps that are not the game's
	ZoneLike         string   `json:"zoneLike"`    // the map a new zone takes its sky and light from unless told
	Notes            []string `json:"notes"`
}

// MapInfo is one of the game's maps.
type MapInfo struct {
	Name     string   `json:"name"`
	Folder   string   `json:"folder"`
	Display  string   `json:"displayName,omitempty"`
	Files    []string `json:"files"`
	Exported bool     `json:"exported"`
}

// Arrival is a named place of one of the game's maps where Link can be set down.
type Arrival struct {
	Name     string  `json:"name"`
	Position Vec3    `json:"position"`
	Yaw      float64 `json:"yaw"`
}

// Placement is one of the game's own.
type Placement struct {
	ID       string `json:"id"`
	Actor    string `json:"actor"`
	Layer    string `json:"layer"`
	Position Vec3   `json:"position"`
	Rotation Vec3   `json:"rotation"` // degrees
	Scale    Vec3   `json:"scale"`
}

// MapData is a map as the game has it.
type MapData struct {
	Name       string               `json:"name"`
	Placements []Placement          `json:"placements"`
	Models     map[string]ModelInfo `json:"models"`
}

// ModelInfo is an actor's preview.
type ModelInfo struct {
	URL      string   `json:"url"`
	Textures []string `json:"textures,omitempty"`
	Low      *Vec3    `json:"low,omitempty"` // its box, where it was measured
	High     *Vec3    `json:"high,omitempty"`
}

// AssetQuery searches the game's library.
type AssetQuery struct {
	Type     string
	Query    string
	Category string
	Offset   int
	Limit    int
}

// AssetPage is a page of results.
type AssetPage struct {
	Type       string           `json:"type"`
	Total      int              `json:"total"`
	Offset     int              `json:"offset"`
	Items      []map[string]any `json:"items"`
	Categories map[string]int   `json:"categories,omitempty"`
}

// Problem is something a build found.
type Problem struct {
	Severity string `json:"severity"` // error, warning
	Message  string `json:"message"`
	Object   string `json:"object,omitempty"`
}

// BuildReport is what a build made.
type BuildReport struct {
	OK          bool      `json:"ok"`
	Folder      string    `json:"folder"`
	Output      string    `json:"output,omitempty"`
	Props       int       `json:"props"`
	Placed      int       `json:"placed"`
	Colliders   int       `json:"colliders"`
	Changes     int       `json:"changes"`
	Patches     int       `json:"patches"`
	Changed     bool      `json:"changed"`               // the content differs from the last build
	Checked     bool      `json:"checked"`               // the engine's own checker ran
	Permissions []string  `json:"permissions,omitempty"` // what the mod asks its player for
	Problems    []Problem `json:"problems"`
}
