// The studio's own window: everything it shows comes of the studio's core in this same program, and every change is one
// of the core's operations, the same ones an agent has.
#pragma once
#include <algorithm>
#include <array>
#include <atomic>
#include <cfloat>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <functional>
#include <map>
#include <memory>
#include <optional>
#include <set>
#include <string>
#include <unordered_map>
#include <unordered_set>
#include <vector>
#include "imgui.h"
#include "json.hpp"

using J = nlohmann::json;
using std::string; using std::vector; using std::function; using std::optional; using std::pair; using std::map; using std::unordered_map; using std::set;
typedef function<void(J result, bool ok)> Done;

// ---- small mathematics ----
struct V3 { float x = 0, y = 0, z = 0; V3() {} V3(float a, float b, float c) : x(a), y(b), z(c) {}
  V3 operator+(V3 o) const { return {x + o.x, y + o.y, z + o.z}; } V3 operator-(V3 o) const { return {x - o.x, y - o.y, z - o.z}; } V3 operator*(float k) const { return {x * k, y * k, z * k}; } V3 operator*(V3 o) const { return {x * o.x, y * o.y, z * o.z}; } float operator[](int i) const { return (&x)[i]; } float& operator[](int i) { return (&x)[i]; } };
inline float dot(V3 a, V3 b) { return a.x * b.x + a.y * b.y + a.z * b.z; }
inline V3 cross(V3 a, V3 b) { return {a.y * b.z - a.z * b.y, a.z * b.x - a.x * b.z, a.x * b.y - a.y * b.x}; }
inline float len(V3 a) { return sqrtf(dot(a, a)); }
inline V3 norm(V3 a) { float l = len(a); return l > 1e-12f ? a * (1 / l) : V3(0, 0, 0); }
template <class T> T clampv(T v, T a, T b) { return v < a ? a : v > b ? b : v; }
struct M4 { float m[16]; }; // columns, as OpenGL has them
M4 identity(); M4 mul(const M4& a, const M4& b); M4 inverse(const M4& a);
M4 compose(V3 p, V3 degrees, V3 s);                    // the game's order of turning: Rz * Ry * Rx
void decompose(const M4& m, V3& p, V3& degrees, V3& s);
V3 at(const M4& m, V3 p); V3 along(const M4& m, V3 d);
struct Box { V3 lo{1e30f, 1e30f, 1e30f}, hi{-1e30f, -1e30f, -1e30f}; bool empty() const { return lo.x > hi.x; } void add(V3 p) { for (int i = 0; i < 3; i++) { lo[i] = std::min(lo[i], p[i]); hi[i] = std::max(hi[i], p[i]); } } void add(const Box& b) { if (!b.empty()) { add(b.lo); add(b.hi); } } V3 mid() const { return (lo + hi) * .5f; } V3 size() const { return hi - lo; } };
Box moved(const Box& b, const M4& m);

// ---- the core ----
void op(const string& name, J args = J::object(), Done done = {}, bool quiet = false); // done comes on the window's thread
void fetch(const string& url, function<void(string body, bool ok)> done);              // a file of the studio's, read aside
string fetchNow(const string& url, bool& ok);                                          // (on a worker's thread)
void aside(function<void()> work, function<void()> then = {});                         // work elsewhere, then back here
void apart(function<void()> work, function<void()> then = {});                         // long work, not shown as loading
string tempFile(const string& name);                                                     // a place for a file on its way into a project
bool writeFile(const string& path, const string& bytes); string readFile(const string& path, bool& ok);
void codec(J job, function<void(double)> tell, Done done); void stopCodec(); extern function<void(double t, vector<uint8_t>& rgba)> filmer; // video, in and out
void onMain(function<void()> f);                                                        // from any thread
string esc(const string& s);                                                            // for a URL
extern std::atomic<int> loads;                                                          // how many are on their way

// ---- what is open ----
struct App {
  J st = J::object(), engine = J::object(), caps = J::object(), projects = J::array(), previews = J::object(), play = J::object();
  int rev = 0, held = 0; vector<string> sel; string tab = "assets", space = "scene", version;
  J problems = J::array(), report; map<string, J> jobs;
  struct Said { string at, by, text; bool ok, change; double t; }; vector<Said> said;
  bool online = true;
  J* scene(); J* project(); J* object(const string& id); bool ready() { return engine.value("ready", false); }
  bool inGame() { return play.value("live", false) && play.value("phase", string()).rfind("in scene", 0) == 0; }
  bool running() { return play.value("playing", false); }
  vector<string> only(char k); // the selection's objects (o) or placements of the game (p)
  void pick(vector<string> keys, bool add = false);
};
extern App app;
void refresh(); void poll();
void toast(const string& text, const char* kind = ""); // "", warn, bad
inline string str(const J& j, const char* k, const string& d = "") { if (!j.is_object()) return d; auto i = j.find(k); return i != j.end() && i->is_string() ? i->get<string>() : d; }
inline double number(const J& j, const char* k, double d = 0) { if (!j.is_object()) return d; auto i = j.find(k); return i != j.end() && i->is_number() ? i->get<double>() : d; }
inline bool flag(const J& j, const char* k, bool d = false) { if (!j.is_object()) return d; auto i = j.find(k); return i != j.end() && i->is_boolean() ? i->get<bool>() : d; }
extern const J nothing, noList, noObject;
inline const J& sub(const J& j, const char* k) { if (!j.is_object()) return nothing; auto i = j.find(k); return i != j.end() ? *i : nothing; }
inline const J& list(const J& j, const char* k) { const J& x = sub(j, k); return x.is_array() ? x : noList; }
inline const J& dict(const J& j, const char* k) { const J& x = sub(j, k); return x.is_object() ? x : noObject; }
inline V3 vec(const J& a, V3 d = {}) { if (!a.is_array() || a.size() < 3) return d; return {a[0].get<float>(), a[1].get<float>(), a[2].get<float>()}; }
inline double r4(double v) { return std::round(v * 1e4) / 1e4; }
inline J arr(V3 v) { return J::array({r4(v.x), r4(v.y), r4(v.z)}); }
const J* byId(const J& l, const string& id);
string low(string s); bool has(const string& s, const string& part); string format(const char* f, ...); vector<string> split(const string& s, char c); string trim(const string& s); string base(const string& path);
string setting(const string& key, const string& d = ""); void setSetting(const string& key, const string& v); // remembered on this PC

// ---- the window's pieces ----
namespace ui {
enum Kind { PLAIN, ON, GO, STOP, QUIET, CHOSEN };
struct Look { ImVec4 bg, panel, raise, line, text, dim, gold, sky, bad, ok, field, on, onText, go, goLine, goText, stop, stopText, edge; float round; ImVec4 top0, top1; uint32_t air; };
extern Look look; extern float S; extern ImFont *font, *mono, *bold; // S: the screen's scale
struct Theme { const char *id, *name, *about; }; extern const Theme themes[4]; extern int theme; void setTheme(int i);
inline ImU32 col(ImVec4 c, float a = 1) { c.w *= a; return ImGui::ColorConvertFloat4ToU32(c); }
bool button(const string& label, int kind = PLAIN, bool enabled = true, const string& tip = "", float w = 0);
void tip(const string& t); void dim(const string& t, bool wrap = true); void text(const string& t); void monoText(const string& t); void title(const string& t); void tint(const string& t, ImVec4 c);
bool sect(const string& title); void endSect(); // a part of a side panel
void field(const string& label, float w = 0);    // its name, then the next piece fills the row
void same(float gap = 6); void flow(const string& next, float gap = 6, float extra = 0); // on the same line while the next button fits
optional<string> input(const char* id, const string& now, const string& hint = "", float w = -1);  // gives the text when it is done with
bool live(const char* id, string& v, const string& hint = "", float w = -1);                          // gives every letter
optional<string> area(const char* id, const string& now, int rows, bool code = false, float h = 0);
optional<double> num(const char* id, double now, double step = .1, double lo = -1e9, double hi = 1e9, float w = -1, const char* fmt = nullptr);
optional<double> slide(const char* id, double now, double lo, double hi, double step, float w = -1, double* see = nullptr); // (see: while it moves)
optional<J> v3(const char* id, const J& now, double step = .05, double lo = -1e9);
optional<bool> check(const string& label, bool now, const string& tip = "");
typedef vector<pair<string, string>> Names; // what it is, what it is called
optional<string> pick(const char* id, const Names& l, const string& now, float w = -1);
Names names(std::initializer_list<const char*> l); Names named(const J& l, const char* none = nullptr); // a list of things with id and name
optional<string> color(const char* id, const string& now);
optional<string> choose(const char* id, const string& kind, const string& now, const string& hint = "", float w = -1); // one of the game's names
ImTextureID image(const string& url, ImVec2* size = nullptr); void forgetImage(const string& url); void picture(const string& url, float w, float h, bool cover = true);
bool row(const char* id, const string& label, bool on, const string& right = "", int indent = 0, bool faint = false, ImVec4 tag = {0, 0, 0, 0}, const char* letter = nullptr);
bool begin(const char* id, float w, float h = 0, bool pad = false); void end(); // a part that scrolls by itself
void ask(const string& title, const string& text, function<void()> yes, const char* word = "Yes");
void prompt(const string& title, const string& now, function<void(string)> done);
void dialog(const string& title, const string& sub, function<void()> body, const string& ok, function<bool()> done, float w = 560);
void closeDialog(); bool dialogOpen(); void drawDialogs(); void drawToasts();
void files(const char* what, const char* kinds, function<void(string path)> done); // the system's own window for a file
void copy(const string& t); void dots(const string& t, float w);
}

// ---- the view ----
struct Shot { int id; J args; };
namespace view {
extern bool host, collision, grid, markers, standins, steep; extern int lookAs; extern string tool; extern bool snap, own; extern bool filming, bare;
void init(); void sync(); void setMap(const string& map, J data); void setSky(uint32_t c); void setHour(double h);
void draw(ImVec2 size); // the picture and everything done on it
bool wants();           // something moves or came in: another picture
V3 middle(); V3 dropAt(ImVec2 screen); void frame(const vector<string>& keys); void frameScene(); void frameGround(const string& id);
const J* placement(const string& id); J placementNow(const J& p); const J& mapData(); bool mapReady();
void previewsCame(); void reread(); void forget(); void select(); bool flying(); void shot(Shot s); void eye(V3& e, V3& look); void setEye(V3 e, V3 look, float fov, float roll);
struct Brush { string id, tool; float radius = 8, strength = .1f, hardness = .2f, height = 0, step = 2; int layer = 0; bool click = false, on = false; }; void setBrush(Brush b); void setLine(vector<V3> p); extern function<void(Brush, J points, float target)> stroked; extern function<void(V3)> placed;
struct Who { string id; optional<V3> position; optional<float> yaw; optional<bool> visible; }; struct Moment { bool view = false; V3 eye, look; float fov = 60, roll = 0, shake = 0; vector<Who> who; optional<V3> link; optional<float> linkYaw; };
void pretend(const Moment* m); void way(vector<V3> line, vector<pair<V3, V3>> keys, vector<bool> cut); void film(int w, int h, vector<uint8_t>& rgba); void strokeDone(const string& id);
ImTextureID portrait(const string& url, int w, int h, float yaw, float up, float near, bool again); // a model by itself
bool anyLeft(); extern uint32_t picture; extern ImVec2 origin, size;
}

// ---- the panels ----
void drawTop(); void drawLeft(); void drawRight(); void drawStatus(); void drawOverlay(ImVec2 at); void drawTabs(float h); void keys();
void setSpace(const string& k); void setTool(const string& t); void duplicate(); void removeSelected(); void startPlay(); void place(const string& actor, optional<V3> at = {}); void armBrush(); void unread(const string& url); void showProblems(J l);
void readTextures(vector<string> names, function<void(bool)> then); void texturePick(function<void(J)> done, bool games, string q = ""); void wantPreviews(); void loadMap(); void askMajora(const string& import);
void tabMap(); void tabSongs(); void tabScripts(); void tabInventory(); void tabMusic(); void tabCutscenes(); void tabEvents(); void tabTitle(); void tabInterface(); void tabMajora();
void tickMusic(); void tickTitle(); void tickCine(double dt); void cineOverlay(ImVec2 at, ImVec2 size); void leaveCine(); void stopMusic(); void dropped(const string& path, ImVec2 at);

// ---- the main menu ----
extern bool menuOn; void drawMenu(ImVec2 V); void openMenu(); void looksDialog(); void saveThumb(); void menuStart(); void renew(); void menuTick(); void updateDialog(); extern J upd; // (upd: what is known of a newer version)

// ---- sound ----
namespace snd {
struct Clip { vector<float> l, r; int rate = 48000; double length() const { return double(l.size()) / rate; } };
bool decode(const string& bytes, const string& name, Clip& out, string& why); string ogg(const vector<float>& l, const vector<float>& r, int rate, float quality);
void play(std::shared_ptr<Clip> c, double from, bool loop, double a, double b); void stop(); bool playing(); double time();
}
