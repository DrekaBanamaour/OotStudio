// The studio's window: opens it, lays it out, and passes everything between it and the core.
#define GLFW_INCLUDE_NONE
#include <GLFW/glfw3.h>
#include <condition_variable>
#include <deque>
#include <fstream>
#include <mutex>
#include <thread>
#include "app.h"
#include "gl.h"
#include "imgui_impl_glfw.h"
#include "imgui_impl_opengl3.h"
#include "imgui_internal.h"
#include "ImGuizmo.h"
#ifdef _WIN32
#include <windows.h>
#include <commdlg.h>
#include <shellapi.h>
#endif
extern "C" { // (the core's side: internal/native)
char* goOp(char* name, char* args, int* n, int* ok); char* goGet(char* url, int* n, int* ok); void goShot(char* id, char* data, int n);
int studioRun(const char* version, const char* settings, const char* stop); void studioEvent(const char* json); void studioShow();
}
#include "icon.h"
string shotNow(const J& a); string pngOf(int w, int h, const vector<uint8_t>& px);
App app; std::atomic<int> loads{0}; static GLFWwindow* win; static std::atomic<bool> woke{true}; static int stir = 5;

void studioSlip(const char* w, const char* f, int l) { static std::set<string> said_; string k = string(f) + ":" + std::to_string(l); if (said_.insert(k).second) fprintf(stderr, "slip: %s %s\n", k.c_str(), w); }
// ---- work aside ----
struct Lane { std::deque<function<void()>> q; std::mutex m; std::condition_variable c; vector<std::thread> t; void start(int n) { for (int i = 0; i < n; i++) { t.emplace_back([this] { for (;;) { function<void()> f; { std::unique_lock<std::mutex> l(m); c.wait(l, [this] { return !q.empty(); }); f = std::move(q.front()); q.pop_front(); } f(); } }); t.back().detach(); } } void put(function<void()> f) { { std::lock_guard<std::mutex> l(m); q.push_back(std::move(f)); } c.notify_one(); } };
static Lane &edits = *new Lane, &slow = *new Lane, &files_ = *new Lane; // (never taken down: a thread may still be at work as the program ends)
static std::mutex mm; static std::deque<function<void()>> mains;
void onMain(function<void()> f) { { std::lock_guard<std::mutex> l(mm); mains.push_back(std::move(f)); } woke = true; if (win) glfwPostEmptyEvent(); }
void aside(function<void()> w, function<void()> t) { loads++; files_.put([=] { w(); onMain([=] { loads--; if (t) t(); }); }); }
string fetchNow(const string& url, bool& ok) { int n = 0, k = 0; char* p = goGet((char*)url.c_str(), &n, &k); string s(p ? p : "", n); free(p); ok = k != 0; return s; }
void fetch(const string& url, function<void(string, bool)> d) { auto s = std::make_shared<string>(); auto ok = std::make_shared<bool>(false); aside([=] { *s = fetchNow(url, *ok); }, [=] { d(*s, *ok); }); }
void apart(function<void()> w, function<void()> t) { slow.put([=] { w(); onMain([=] { if (t) t(); }); }); }
string settingsDir; bool windowFocused() { return win && glfwGetWindowAttrib(win, GLFW_FOCUSED); } void quitWindow() { glfwSetWindowShouldClose(win, 1); } string tempFile(const string& n) { static std::atomic<int> c{0}; return settingsDir + "/cache/uploads/" + std::to_string(time(nullptr)) + "-" + std::to_string(c++) + "-" + n; }
#ifdef _WIN32
static std::wstring wide(const string& s) { int n = MultiByteToWideChar(CP_UTF8, 0, s.c_str(), -1, 0, 0); std::wstring o(n, 0); MultiByteToWideChar(CP_UTF8, 0, s.c_str(), -1, &o[0], n); o.resize(n - 1); return o; }
static FILE* open_(const string& p, const char* m) { return _wfopen(wide(p).c_str(), wide(m).c_str()); }
#else
static FILE* open_(const string& p, const char* m) { return fopen(p.c_str(), m); }
#endif
bool writeFile(const string& p, const string& b) { FILE* f = open_(p, "wb"); if (!f) return false; bool ok = fwrite(b.data(), 1, b.size(), f) == b.size(); fclose(f); return ok; }
string readFile(const string& p, bool& ok) { FILE* f = open_(p, "rb"); ok = f != nullptr; string s; if (!f) return s; char b[65536]; size_t n; while ((n = fread(b, 1, sizeof b, f))) s.append(b, n); fclose(f); return s; }
// ---- video: written and read by a page of its own out of sight (the core starts it) ----
function<void(double, vector<uint8_t>&)> filmer; static function<void(double)> telling;
extern "C" char* goCodec(char* job, int* n, int* ok); extern "C" void goCodecStop();
void codec(J job, function<void(double)> tell, Done done) { telling = tell; string j = job.dump(); auto r = std::make_shared<string>(); auto ok = std::make_shared<int>(0); apart([=] { int n = 0; char* p = goCodec((char*)j.c_str(), &n, ok.get()); r->assign(p ? p : "", n); free(p); }, [=] { telling = {}; done(J(*r), *ok != 0); }); }
void stopCodec() { goCodecStop(); }
extern "C" int studioFrame(double t, unsigned char* out) { struct W { std::mutex m; std::condition_variable c; bool done = false; }; auto w = std::make_shared<W>(); auto px = std::make_shared<vector<uint8_t>>(); onMain([=] { if (filmer) filmer(t, *px); { std::lock_guard<std::mutex> l(w->m); w->done = true; } w->c.notify_one(); }); std::unique_lock<std::mutex> l(w->m); if (!w->c.wait_for(l, std::chrono::seconds(20), [&] { return w->done; }) || px->size() != 1920 * 1080 * 4) return 0; memcpy(out, px->data(), px->size()); return 1; }
static bool isSlow(const string& n) { static const std::set<string> l = {"job_status", "texture_read", "project_build", "project_export", "map_export", "minimap_draw", "collision_generate", "asset_import", "terrain_check", "studio_status", "map_list", "map_arrivals", "data_files", "data_read", "inventory_get", "event_read", "event_run", "cutscene_play"}; return l.count(n) || n.rfind("asset_", 0) == 0 || n.rfind("mm_", 0) == 0 || n.rfind("game_", 0) == 0 || n.rfind("playtest_", 0) == 0; }
void op(const string& name, J args, Done done, bool quiet) {
  for (auto i = args.begin(); i != args.end();) if (i->is_null() && name != "data_patch_add") i = args.erase(i); else ++i;
  string a = args.dump(-1, ' ', false, J::error_handler_t::replace); (isSlow(name) ? slow : edits).put([=] { int n = 0, ok = 0; char* p = goOp((char*)name.c_str(), (char*)a.c_str(), &n, &ok); auto r = std::make_shared<J>(); string raw(p ? p : "", n); free(p); if (ok == 2) *r = raw; else *r = J::parse(raw, nullptr, false); if (r->is_discarded()) *r = J(); 
    onMain([=] { if (!ok) { if (!quiet) toast(str(*r, "message", "It did not work.") + (str(*r, "hint").empty() ? "" : " (" + str(*r, "hint") + ")"), "bad"); } if (done) done(*r, ok != 0); }); });
}
string setting(const string&, const string&); static J settings = J::object(); static string settingsFile;
string setting(const string& k, const string& d) { return str(settings, k.c_str(), d); }
void setSetting(const string& k, const string& v) { settings[k] = v; std::ofstream(settingsFile) << settings.dump(1); }

// ---- what is open ----
J* App::scene() { string a = str(st, "active"); auto i = st.find("scenes"); if (i != st.end() && i->is_array()) for (auto& s : *i) if (str(s, "id") == a) return &s; return nullptr; }
J* App::project() { auto i = st.find("project"); return i != st.end() && i->is_object() ? &*i : nullptr; }
J* App::object(const string& id) { static int rev = -1; static string active; static unordered_map<string, size_t> at_; J* s = scene(); if (!s) return nullptr; auto& l = (*s)["objects"]; if (!l.is_array()) return nullptr; if (rev != this->rev || active != str(st, "active") || at_.size() != l.size()) { rev = this->rev; active = str(st, "active"); at_.clear(); for (size_t i = 0; i < l.size(); i++) at_[str(l[i], "id")] = i; } auto i = at_.find(id); return i == at_.end() || i->second >= l.size() ? nullptr : &l[i->second]; }
vector<string> App::only(char k) { vector<string> o; for (auto& s : sel) if (s[0] == k) o.push_back(s.substr(2)); return o; }
void App::pick(vector<string> k, bool add) { if (add) { bool all = !k.empty(); for (auto& x : k) all &= std::count(sel.begin(), sel.end(), x) > 0; if (all) { for (auto& x : k) sel.erase(std::remove(sel.begin(), sel.end(), x), sel.end()); } else for (auto& x : k) if (!std::count(sel.begin(), sel.end(), x)) sel.push_back(x); } else sel = k; view::select(); }
static bool fetching, again; static string shownScene, shownMap; static bool first = true;
static void opened() {
  J* s = app.scene(); if (s) { for (auto k : {"overrides", "environment"}) if (!(*s)[k].is_object()) (*s)[k] = J::object(); for (auto k : {"objects", "rooms"}) if (!(*s)[k].is_array()) (*s)[k] = J::array(); } auto& l = app.sel; l.erase(std::remove_if(l.begin(), l.end(), [](const string& k) { return k[0] == 'o' && !app.object(k.substr(2)); }), l.end());
  view::sync(); view::setHour(s ? number(dict(*s, "environment"), "hour", 12) : 12); string m = s ? str(*s, "map") : ""; if (m != shownMap) { shownMap = m; loadMap(); } armBrush(); string a = str(app.st, "folder") + "/" + str(app.st, "active"); if (a != shownScene) { shownScene = a; app.sel.clear(); view::frameScene(); auto n = std::make_shared<int>(0); } wantPreviews();
}
void refresh() { if (fetching) { again = true; return; } fetching = true; auto j = std::make_shared<J>(); files_.put([=] { bool ok; string b = fetchNow("/api/state", ok); if (ok) *j = J::parse(b, nullptr, false); onMain([=] { fetching = false; if (j->is_object()) { app.st = std::move(*j); app.held = (int)number(app.st, "rev"); app.rev++; /* (every list made of the last state goes by it) */ if (!app.st["scenes"].is_array()) app.st["scenes"] = J::array(); opened(); } if (again) { again = false; refresh(); } }); }); }
void poll() { op("studio_status", J::object(), [](J r, bool ok) { if (!ok) return; app.engine = r["engine"]; app.play = r["engine"]; app.caps = r["capabilities"]; app.projects = list(r, "projects"); static string stamp; string f = str(r, "files"); bool other = !stamp.empty() && stamp.substr(0, stamp.rfind(' ')) == f.substr(0, f.rfind(' ')) && f != stamp; stamp = f; if (other) view::forget(); /* (word of a change can be missed: what is shown is held against what is) */ if (other || (!fetching && app.st.is_object() && (int)number(r, "rev") != app.held)) refresh(); bool was = first; first = false; if (was && app.ready()) { wantPreviews(); } }, true); }
void renew() { view::forget(); refresh(); poll(); toast("Read again."); }
static std::deque<Shot> shots; static vector<pair<string, pair<J, double>>> waiting;
void studioEvent(const char* json) { auto e = std::make_shared<J>(J::parse(json, nullptr, false)); onMain([e] { string t = str(*e, "type"), by = str(*e, "by"); const J& d = sub(*e, "data"); auto say = [&](const string& text, bool ok, bool ch) { char b[16]; time_t n = time(nullptr); strftime(b, 16, "%H:%M:%S", localtime(&n)); app.said.push_back({b, by, text, ok, ch, ImGui::GetTime()}); if (app.said.size() > 300) app.said.erase(app.said.begin()); };
  if (t == "changed" || t == "scene" || t == "project") { if (t == "project") poll(); if (!by.empty() && by != "editor" && !str(d, "label").empty()) say(str(d, "label"), true, true); refresh(); } else if (t == "viewshot") waiting.push_back({str(d, "id"), {sub(d, "args"), ImGui::GetTime()}}); else if (t == "codec") { if (telling) telling(number(d, "at")); } else if (t == "agent") { if (!str(d, "state").empty()) say("connected", true, false); else say(str(d, "tool"), flag(d, "ok"), false); } else if (t == "job") { string id = str(d, "id"); if (str(d, "state") == "running") app.jobs[id] = d; else app.jobs.erase(id); } }); }
void studioShow() { onMain([] { if (win) { glfwRestoreWindow(win); glfwFocusWindow(win); glfwRequestWindowAttention(win); } }); }
static void takeShots() { if (waiting.empty() || fetching) return; auto& w = waiting.front(); string sc = str(w.second.first, "scene"); double t = ImGui::GetTime() - w.second.second; if (!sc.empty() && sc != str(app.st, "active")) { if (t < 1) { static string asked; if (asked != w.first) { asked = w.first; op("scene_open", {{"scene", sc}}); } } if (t < 10) return; } if (t < .3 || (loads > 0 && t < 15)) return; string p = shotNow(w.second.first); goShot((char*)w.first.c_str(), (char*)p.data(), (int)p.size()); waiting.erase(waiting.begin()); }

// ---- the system's own windows ----
void ui::files(const char* what, const char* kinds, function<void(string)> done) { // kinds: "*.png;*.jpg"
#ifdef _WIN32
  string w = what, k = kinds; slow.put([=] { std::wstring f = wide(w) + L'\0' + wide(k) + L'\0' + L"Every file" + L'\0' + L"*.*" + L'\0' + L'\0'; wchar_t p[4096] = {0}; OPENFILENAMEW o{}; o.lStructSize = sizeof o; o.lpstrFilter = f.c_str(); o.lpstrFile = p; o.nMaxFile = 4096; o.Flags = OFN_FILEMUSTEXIST | OFN_NOCHANGEDIR | OFN_EXPLORER; if (GetOpenFileNameW(&o)) { int n = WideCharToMultiByte(CP_UTF8, 0, p, -1, 0, 0, 0, 0); string s(n, 0); WideCharToMultiByte(CP_UTF8, 0, p, -1, &s[0], n, 0, 0); s.resize(n - 1); onMain([=] { done(s); }); } });
#else
  if (const char* f = getenv("STUDIO_TEST_FILE")) done(f);
#endif
}

// ---- drawing ----
static float leftW = 285, rightW = 340, lowH = 300;
static void grip(const char* id, ImVec2 p, ImVec2 z, bool upright, float& v, float sign, float lo, float hi, const char* key) { ImGui::SetCursorScreenPos(p); ImGui::InvisibleButton(id, z); if (ImGui::IsItemHovered() || ImGui::IsItemActive()) { ImGui::SetMouseCursor(upright ? ImGuiMouseCursor_ResizeEW : ImGuiMouseCursor_ResizeNS); ImGui::GetForegroundDrawList()->AddRectFilled({p.x + (upright ? z.x / 2 - 1 : 0), p.y + (upright ? 0 : z.y / 2 - 1)}, {p.x + (upright ? z.x / 2 + 1 : z.x), p.y + (upright ? z.y : z.y / 2 + 1)}, ui::col(ui::look.gold)); } if (ImGui::IsItemActive()) v = clampv(v + sign * (upright ? ImGui::GetIO().MouseDelta.x : ImGui::GetIO().MouseDelta.y) / ui::S, lo, hi); if (ImGui::IsItemDeactivated()) setSetting(key, std::to_string((int)v)); }
static bool part(const char* id, ImVec2 p, ImVec2 z, ImVec2 pad, ImVec4 bg, bool scroll = true) { ImGui::SetCursorScreenPos(p); ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, pad); ImGui::PushStyleColor(ImGuiCol_ChildBg, bg); bool b = ImGui::BeginChild(id, z, ImGuiChildFlags_AlwaysUseWindowPadding, scroll ? 0 : ImGuiWindowFlags_NoScrollbar | ImGuiWindowFlags_NoScrollWithMouse); ImGui::PopStyleColor(); ImGui::PopStyleVar(); return b; }
static void menuUI() {
  using namespace ui; ImVec2 V = ImGui::GetMainViewport()->Size; ImGui::SetNextWindowPos({0, 0}); ImGui::SetNextWindowSize(V); ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(0, 0)); ImGui::PushStyleColor(ImGuiCol_WindowBg, look.bg); ImGui::Begin("##studio", nullptr, ImGuiWindowFlags_NoDecoration | ImGuiWindowFlags_NoMove | ImGuiWindowFlags_NoSavedSettings | ImGuiWindowFlags_NoBringToFrontOnFocus | ImGuiWindowFlags_NoScrollWithMouse); ImGui::PopStyleColor(); ImGui::PopStyleVar(); part("back", {0, 0}, V, {0, 0}, {0, 0, 0, 1}, false); view::bare = true; view::draw(V); view::bare = false; end(); part("menu", {0, 0}, V, {0, 0}, {0, 0, 0, 0}, false); drawMenu(V); end(); drawDialogs(); ImGui::End(); drawToasts();
}
static void frameUI() {
  if (menuOn) return menuUI();
  using namespace ui; ImGuiViewport* v = ImGui::GetMainViewport(); ImVec2 V = v->Size; ImGui::SetNextWindowPos({0, 0}); ImGui::SetNextWindowSize(V); ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(0, 0)); ImGui::PushStyleColor(ImGuiCol_WindowBg, look.bg); ImGui::Begin("##studio", nullptr, ImGuiWindowFlags_NoDecoration | ImGuiWindowFlags_NoMove | ImGuiWindowFlags_NoSavedSettings | ImGuiWindowFlags_NoBringToFrontOnFocus | ImGuiWindowFlags_NoScrollWithMouse); ImGui::PopStyleColor(); ImGui::PopStyleVar();
  float top = 46 * S, foot = 26 * S, L = leftW * S, R = rightW * S, B = std::min(lowH * S, V.y - top - foot - 120 * S); ImDrawList* d = ImGui::GetWindowDrawList(); d->AddRectFilledMultiColor({0, 0}, {V.x, top}, col(look.top0), col(look.top0), col(look.top1), col(look.top1));
  float mx = L, mw = std::max(80 * S, V.x - L - R), mh = V.y - top - foot - B;
  part("top", {0, 0}, {V.x, top}, {10 * S, 9 * S}, {0, 0, 0, 0}, false); drawTop(); end(); d->AddLine({0, top - 1}, {V.x, top - 1}, col(theme == 3 ? look.on : look.line), theme == 3 ? 3 : 1);
  part("left", {0, top}, {L - 1, V.y - top - foot}, {10 * S, 6 * S}, look.panel); drawLeft(); end();
  part("right", {V.x - R, top}, {R, V.y - top - foot}, {11 * S, 6 * S}, look.panel); drawRight(); end();
  part("mid", {mx, top}, {mw, mh}, {0, 0}, {0, 0, 0, 1}, false); ImVec2 at = ImGui::GetCursorScreenPos(); view::draw({mw, mh}); cineOverlay(at, {mw, mh}); ImGui::SetCursorScreenPos({at.x + 10 * S, at.y + 10 * S}); ImGui::Dummy({0, 0}); ImGui::SetCursorScreenPos({at.x + 10 * S, at.y + 10 * S}); drawOverlay(at); if (theme == 3) { ImDrawList* w = ImGui::GetWindowDrawList(); ImVec2 c(at.x + mw / 2, at.y + mh / 2); w->AddLine({c.x - 11, c.y}, {c.x + 11, c.y}, col(look.on)); w->AddLine({c.x, c.y - 11}, {c.x, c.y + 11}, col(look.on)); } end();
  part("low", {mx, top + mh}, {mw - 1, B}, {10 * S, 0}, look.panel, false); drawTabs(B); end(); d->AddLine({mx, top + mh}, {mx + mw, top + mh}, col(look.line));
  part("foot", {0, V.y - foot}, {V.x, foot}, {10 * S, 4 * S}, look.panel, false); drawStatus(); end(); d->AddLine({0, V.y - foot}, {V.x, V.y - foot}, col(look.line));
  grip("gl", {L - 3 * S, top}, {6 * S, V.y - top - foot}, true, leftW, 1, 190, 560, "left"); grip("gr", {V.x - R - 3 * S, top}, {6 * S, V.y - top - foot}, true, rightW, -1, 240, 620, "right"); grip("gb", {mx + 4 * S, top + mh - 3 * S}, {mw - 8 * S, 6 * S}, false, lowH, -1, 120, 900, "low");
  drawDialogs(); ImGui::End(); drawToasts();
}
static void drop(GLFWwindow*, int n, const char** p) { double x, y; glfwGetCursorPos(win, &x, &y); for (int i = 0; i < n; i++) dropped(p[i], {(float)x, (float)y}); stir = 5; }
static void fonts() { ImGuiIO& io = ImGui::GetIO(); auto try_ = [&](std::initializer_list<const char*> l, ImFont* into = nullptr) -> ImFont* { for (auto f : l) if (FILE* h = fopen(f, "rb")) { fclose(h); ImFontConfig c; c.MergeMode = into != nullptr; c.DstFont = into; return io.Fonts->AddFontFromFileTTF(f, 14.5f, &c); } return nullptr; };
  auto sym = [&](ImFont* f) { try_({"C:/Windows/Fonts/seguisym.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"}, f); try_({"C:/Windows/Fonts/YuGothM.ttc", "C:/Windows/Fonts/msgothic.ttc"}, f); };
  ui::font = try_({"C:/Windows/Fonts/segoeui.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf"}); if (!ui::font) ui::font = io.Fonts->AddFontDefault(); else sym(ui::font); ui::bold = try_({"C:/Windows/Fonts/seguisb.ttf", "C:/Windows/Fonts/segoeuib.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf"}); if (!ui::bold) ui::bold = ui::font; else sym(ui::bold); ui::mono = try_({"C:/Windows/Fonts/CascadiaMono.ttf", "C:/Windows/Fonts/consola.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", "/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf"}); if (!ui::mono) ui::mono = ui::font; }
int studioRun(const char* version, const char* sf, const char* script) {
  app.version = version; settingsFile = sf; { std::ifstream f(sf); string s((std::istreambuf_iterator<char>(f)), {}); J j = J::parse(s, nullptr, false); if (j.is_object()) settings = j; settingsDir = string(sf).substr(0, string(sf).find_last_of("/\\")); }
  glfwSetErrorCallback([](int c, const char* m) { fprintf(stderr, "window: %d %s\n", c, m); }); if (!glfwInit()) return 1; glfwWindowHint(GLFW_CONTEXT_VERSION_MAJOR, 3); glfwWindowHint(GLFW_CONTEXT_VERSION_MINOR, 3); glfwWindowHint(GLFW_OPENGL_PROFILE, GLFW_OPENGL_CORE_PROFILE); glfwWindowHint(GLFW_OPENGL_FORWARD_COMPAT, 1); glfwWindowHint(GLFW_SCALE_TO_MONITOR, 1); glfwWindowHint(GLFW_VISIBLE, 0);
  int ww = atoi(setting("w", "1600").c_str()), wh = atoi(setting("h", "950").c_str()); win = glfwCreateWindow(std::max(900, ww), std::max(600, wh), (string("OOT Studio ") + version).c_str(), nullptr, nullptr); if (!win) { glfwTerminate(); return 2; } if (setting("max") == "1") glfwMaximizeWindow(win); glfwMakeContextCurrent(win); glfwSwapInterval(1);
  { GLFWimage i{64, 64, ICON}; glfwSetWindowIcon(win, 1, &i); }
  IMGUI_CHECKVERSION(); ImGui::CreateContext(); ImGuiIO& io = ImGui::GetIO(); io.IniFilename = nullptr; io.ConfigFlags |= ImGuiConfigFlags_NavEnableKeyboard; io.ConfigDragClickToInputText = true; io.ConfigInputTextCursorBlink = true; io.ConfigErrorRecoveryEnableTooltip = false; io.ConfigErrorRecoveryEnableDebugLog = getenv("STUDIO_SLIPS") != nullptr; io.MouseDragThreshold = 4; float sx = 1, sy; glfwGetWindowContentScale(win, &sx, &sy); ui::S = sx; fonts(); int th = 0; for (int i = 0; i < 4; i++) if (setting("theme") == ui::themes[i].id) th = i; ui::setTheme(th);
  glfwSetDropCallback(win, drop); glfwSetWindowContentScaleCallback(win, [](GLFWwindow*, float x, float) { ui::S = x; ui::setTheme(ui::theme); }); ImGui_ImplGlfw_InitForOpenGL(win, true); ImGui_ImplOpenGL3_Init("#version 330"); view::init(); view::setSky(ui::look.air);
  leftW = clampv((float)atof(setting("left", "285").c_str()), 190.f, 560.f); rightW = clampv((float)atof(setting("right", "340").c_str()), 240.f, 620.f); lowH = clampv((float)atof(setting("low", "300").c_str()), 120.f, 900.f);
  edits.start(1); slow.start(8); files_.start(std::max(3, (int)std::thread::hardware_concurrency() / 2)); glfwShowWindow(win); menuOn = !(script && *script) && setting("resume") != "1" && setting("start") != "project"; setSetting("resume", ""); menuStart(); refresh(); poll();
  J steps = J::array(); size_t step = 0; double stepAt = 0; if (script && *script) { std::ifstream f(script); string s((std::istreambuf_iterator<char>(f)), {}); steps = J::parse(s, nullptr, false); }
  double lastPoll = 0, last = glfwGetTime(); ImVec2 lastM;
  while (!glfwWindowShouldClose(win)) {
    bool idle = !view::wants() && stir <= 0 && !snd::playing() && !app.said.size() * 0 && waiting.empty() && steps.empty(); if (glfwGetWindowAttrib(win, GLFW_ICONIFIED) && waiting.empty()) glfwWaitEventsTimeout(.5); else if (idle) { glfwWaitEventsTimeout(menuOn && glfwGetWindowAttrib(win, GLFW_FOCUSED) ? 1 / 30. : .25); } else glfwPollEvents();
    { double t = glfwGetTime(); std::deque<function<void()>> q; double until = t + .008; for (;;) { function<void()> f; { std::lock_guard<std::mutex> l(mm); if (mains.empty()) break; f = std::move(mains.front()); mains.pop_front(); } f(); stir = std::max(stir, 3); if (glfwGetTime() > until) { stir = 3; break; } } }
    double t = glfwGetTime(); if (t - lastPoll > 2.5) { lastPoll = t; poll(); } double mxx, myy; glfwGetCursorPos(win, &mxx, &myy); if (fabs(mxx - lastM.x) + fabs(myy - lastM.y) > 0) { stir = std::max(stir, 3); lastM = {(float)mxx, (float)myy}; } if (ImGui::GetIO().WantTextInput) stir = std::max(stir, 1);
    ImGui_ImplOpenGL3_NewFrame(); ImGui_ImplGlfw_NewFrame(); ImGui::NewFrame(); ImGuizmo::BeginFrame(); if (ImGui::IsAnyItemActive() || ImGui::GetIO().MouseWheel || ImGui::IsAnyMouseDown() || ImGui::GetIO().InputQueueCharacters.Size) stir = 4; for (int k = ImGuiKey_NamedKey_BEGIN; k < ImGuiKey_NamedKey_END; k++) if (ImGui::IsKeyDown((ImGuiKey)k)) { stir = 4; break; } if (!menuOn) keys(); menuTick(); tickMusic(); tickTitle(); tickCine(t - last); last = t; frameUI(); ImGui::Render(); int w, h; glfwGetFramebufferSize(win, &w, &h); glViewport(0, 0, w, h); glDisable(GL_SCISSOR_TEST); glClearColor(ui::look.bg.x, ui::look.bg.y, ui::look.bg.z, 1); glClear(GL_COLOR_BUFFER_BIT); ImGui_ImplOpenGL3_RenderDrawData(ImGui::GetDrawData());
    if (steps.is_array() && step < steps.size()) { const J& q = steps[step]; if (stepAt == 0) stepAt = t; string k = str(q, "do"); double wait = number(q, "wait", .2); if (t - stepAt >= wait && (k != "loaded" || (loads == 0 && !fetching))) { if (k == "picture") { vector<uint8_t> px(size_t(w) * h * 4); glReadPixels(0, 0, w, h, GL_RGBA, GL_UNSIGNED_BYTE, px.data()); vector<uint8_t> o(px.size()); for (int y = 0; y < h; y++) memcpy(&o[size_t(y) * w * 4], &px[size_t(h - 1 - y) * w * 4], size_t(w) * 4); for (size_t i = 3; i < o.size(); i += 4) o[i] = 255; std::ofstream(str(q, "file"), std::ios::binary) << pngOf(w, h, o); } else if (k == "tab") app.tab = str(q, "tab"); else if (k == "space") setSpace(str(q, "space")); else if (k == "menu") openMenu(); else if (k == "move") io.AddMousePosEvent((float)number(q, "x"), (float)number(q, "y")); else if (k == "down") io.AddMouseButtonEvent((int)number(q, "b"), true); else if (k == "up") io.AddMouseButtonEvent((int)number(q, "b"), false); else if (k == "type") io.AddInputCharactersUTF8(str(q, "text").c_str()); else if (k == "key") { io.AddKeyEvent((ImGuiKey)(int)number(q, "key"), true); io.AddKeyEvent((ImGuiKey)(int)number(q, "key"), false); } else if (k == "theme") { ui::setTheme((int)number(q, "n")); view::setSky(ui::look.air); } else if (k == "pick") { vector<string> l; for (auto& x : list(q, "sel")) l.push_back(x.get<string>()); app.pick(l); } else if (k == "eye") view::setEye(vec(sub(q, "from")), vec(sub(q, "to")), 60, 0); else if (k == "drop") dropped(str(q, "file"), {(float)number(q, "x"), (float)number(q, "y")}); else if (k == "time") { double a = glfwGetTime(); int n = (int)number(q, "n", 100); for (int i = 0; i < n; i++) { vector<uint8_t> px; view::setBrush({}); view::select(); view::film(1280, 800, px); } fprintf(stderr, "time: %.2f ms a picture, all anew\n", (glfwGetTime() - a) * 1000 / n); } else if (k == "close") glfwSetWindowShouldClose(win, 1); step++; stepAt = 0; } }
    takeShots(); glfwSwapBuffers(win); if (stir > 0) stir--; }
  if (!menuOn) saveThumb(); snd::stop(); int w, h; glfwGetWindowSize(win, &w, &h); bool mx = glfwGetWindowAttrib(win, GLFW_MAXIMIZED); setSetting("max", mx ? "1" : "0"); if (!mx && w > 400) { setSetting("w", std::to_string(w)); setSetting("h", std::to_string(h)); } glfwHideWindow(win); return 0;
}
